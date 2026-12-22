package state

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// PublishLayerVersion stores a new layer version and its zip payload.
func (s *SQLiteStore) PublishLayerVersion(ctx context.Context, layer LambdaLayerVersion, zipBytes []byte) (LambdaLayerVersion, error) {
	var nextVersion int
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) + 1 FROM lambda_layer_versions WHERE layer_name = ?`,
		layer.LayerName,
	).Scan(&nextVersion)
	if err != nil {
		return LambdaLayerVersion{}, err
	}
	layer.Version = nextVersion

	runtimesJSON, err := marshalStringSlice(layer.CompatibleRuntimes)
	if err != nil {
		return LambdaLayerVersion{}, err
	}

	zipDir := filepath.Dir(s.LayerZipPath(layer.LayerName, layer.Version))
	if err := os.MkdirAll(zipDir, 0o755); err != nil {
		return LambdaLayerVersion{}, err
	}
	if err := os.WriteFile(s.LayerZipPath(layer.LayerName, layer.Version), zipBytes, 0o644); err != nil {
		return LambdaLayerVersion{}, err
	}

	_, err = s.db.ExecContext(ctx,
		`INSERT INTO lambda_layer_versions
			(layer_name, version, layer_arn, compatible_runtimes_json, description,
			 code_size, code_sha256, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		layer.LayerName, layer.Version, layer.LayerArn, runtimesJSON, layer.Description,
		layer.CodeSize, layer.CodeSha256,
		layer.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z0700"),
	)
	if err != nil {
		return LambdaLayerVersion{}, err
	}
	return layer, nil
}

// GetLayerVersion returns metadata for a specific layer version.
func (s *SQLiteStore) GetLayerVersion(ctx context.Context, layerName string, version int) (LambdaLayerVersion, error) {
	var layer LambdaLayerVersion
	var runtimesJSON sql.NullString
	var createdAt string
	err := s.db.QueryRowContext(ctx,
		`SELECT layer_name, version, layer_arn, compatible_runtimes_json, description,
		        code_size, code_sha256, created_at
		 FROM lambda_layer_versions WHERE layer_name = ? AND version = ?`,
		layerName, version,
	).Scan(
		&layer.LayerName, &layer.Version, &layer.LayerArn, &runtimesJSON, &layer.Description,
		&layer.CodeSize, &layer.CodeSha256, &createdAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return LambdaLayerVersion{}, ErrLayerNotFound
	}
	if err != nil {
		return LambdaLayerVersion{}, err
	}
	ts, err := parseSQLiteTime(createdAt)
	if err != nil {
		return LambdaLayerVersion{}, err
	}
	layer.CreatedAt = ts.UTC()
	if runtimesJSON.Valid && runtimesJSON.String != "" {
		if err := json.Unmarshal([]byte(runtimesJSON.String), &layer.CompatibleRuntimes); err != nil {
			return LambdaLayerVersion{}, err
		}
	}
	return layer, nil
}

// ListLayerNames returns distinct layer names that have at least one version.
func (s *SQLiteStore) ListLayerNames(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT layer_name FROM lambda_layer_versions ORDER BY layer_name`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// ListLayerVersions returns all versions for a layer name, newest first.
func (s *SQLiteStore) ListLayerVersions(ctx context.Context, layerName string) ([]LambdaLayerVersion, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT layer_name, version, layer_arn, compatible_runtimes_json, description,
		        code_size, code_sha256, created_at
		 FROM lambda_layer_versions WHERE layer_name = ? ORDER BY version DESC`,
		layerName,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LambdaLayerVersion
	for rows.Next() {
		layer, err := scanLayerVersionRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, layer)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, ErrLayerNotFound
	}
	return out, nil
}

// DeleteLayerVersion removes a layer version and its zip file.
func (s *SQLiteStore) DeleteLayerVersion(ctx context.Context, layerName string, version int) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM lambda_layer_versions WHERE layer_name = ? AND version = ?`,
		layerName, version,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrLayerNotFound
	}
	zipPath := s.LayerZipPath(layerName, version)
	_ = os.Remove(zipPath)
	dir := filepath.Dir(zipPath)
	_ = os.Remove(dir)
	return nil
}

// SetLayerVersionArn updates the stored ARN for a published layer version.
func (s *SQLiteStore) SetLayerVersionArn(ctx context.Context, layerName string, version int, layerArn string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE lambda_layer_versions SET layer_arn = ? WHERE layer_name = ? AND version = ?`,
		layerArn, layerName, version,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrLayerNotFound
	}
	return nil
}

// LayerZipPath returns the on-disk path for a layer version zip.
func (s *SQLiteStore) LayerZipPath(layerName string, version int) string {
	return filepath.Join(s.LambdaDataDir(), "layers", layerName, fmt.Sprintf("%d", version), "code.zip")
}

func scanLayerVersionRow(rows *sql.Rows) (LambdaLayerVersion, error) {
	var layer LambdaLayerVersion
	var runtimesJSON sql.NullString
	var createdAt string
	if err := rows.Scan(
		&layer.LayerName, &layer.Version, &layer.LayerArn, &runtimesJSON, &layer.Description,
		&layer.CodeSize, &layer.CodeSha256, &createdAt,
	); err != nil {
		return LambdaLayerVersion{}, err
	}
	ts, err := parseSQLiteTime(createdAt)
	if err != nil {
		return LambdaLayerVersion{}, err
	}
	layer.CreatedAt = ts.UTC()
	if runtimesJSON.Valid && runtimesJSON.String != "" {
		if err := json.Unmarshal([]byte(runtimesJSON.String), &layer.CompatibleRuntimes); err != nil {
			return LambdaLayerVersion{}, err
		}
	}
	return layer, nil
}

func marshalStringSlice(items []string) (string, error) {
	if len(items) == 0 {
		return "", nil
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func marshalLayers(layers []string) (string, error) {
	return marshalStringSlice(layers)
}

func unmarshalLayers(raw sql.NullString) ([]string, error) {
	if !raw.Valid || raw.String == "" {
		return nil, nil
	}
	var layers []string
	if err := json.Unmarshal([]byte(raw.String), &layers); err != nil {
		return nil, err
	}
	return layers, nil
}
