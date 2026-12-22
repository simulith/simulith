package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func (s *SQLiteStore) CreateKey(ctx context.Context, key StoredKMSKey) error {
	enabled := 0
	if key.Enabled {
		enabled = 1
	}
	rotation := 0
	if key.RotationEnabled {
		rotation = 1
	}
	tagsJSON := strings.TrimSpace(key.TagsJSON)
	if tagsJSON == "" {
		tagsJSON = "{}"
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO kms_keys (key_id, arn, description, enabled, key_usage, key_spec, rotation_enabled, tags_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		key.KeyID, key.ARN, key.Description, enabled, key.KeyUsage, key.KeySpec, rotation, tagsJSON, key.CreatedAt,
	)
	return err
}

func scanKMSKey(row scanner) (*StoredKMSKey, error) {
	var key StoredKMSKey
	var enabled int
	var rotation int
	if err := row.Scan(&key.KeyID, &key.ARN, &key.Description, &enabled, &key.KeyUsage, &key.KeySpec, &rotation, &key.TagsJSON, &key.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrKMSKeyNotFound
		}
		return nil, err
	}
	key.Enabled = enabled != 0
	key.RotationEnabled = rotation != 0
	return &key, nil
}

// GetKey loads a key by UUID, ARN, or alias/... name.
func (s *SQLiteStore) GetKey(ctx context.Context, keyIDOrARN string) (*StoredKMSKey, error) {
	id := strings.TrimSpace(keyIDOrARN)
	if id == "" {
		return nil, ErrKMSKeyNotFound
	}
	if strings.HasPrefix(strings.ToLower(id), "alias/") {
		alias, err := s.GetAlias(ctx, id)
		if err != nil {
			return nil, err
		}
		return s.GetKey(ctx, alias.TargetKeyID)
	}
	row := s.db.QueryRowContext(ctx, `
SELECT key_id, arn, description, enabled, key_usage, key_spec, rotation_enabled, tags_json, created_at
FROM kms_keys WHERE key_id = ? OR arn = ?`, id, id)
	return scanKMSKey(row)
}

func (s *SQLiteStore) SetKeyRotation(ctx context.Context, keyIDOrARN string, enabled bool) error {
	key, err := s.GetKey(ctx, keyIDOrARN)
	if err != nil {
		return err
	}
	flag := 0
	if enabled {
		flag = 1
	}
	res, err := s.db.ExecContext(ctx, `UPDATE kms_keys SET rotation_enabled = ? WHERE key_id = ?`, flag, key.KeyID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrKMSKeyNotFound
	}
	return nil
}

func (s *SQLiteStore) UpdateKeyTags(ctx context.Context, keyIDOrARN, tagsJSON string) error {
	key, err := s.GetKey(ctx, keyIDOrARN)
	if err != nil {
		return err
	}
	if strings.TrimSpace(tagsJSON) == "" {
		tagsJSON = "{}"
	}
	res, err := s.db.ExecContext(ctx, `UPDATE kms_keys SET tags_json = ? WHERE key_id = ?`, tagsJSON, key.KeyID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrKMSKeyNotFound
	}
	return nil
}

func (s *SQLiteStore) CreateAlias(ctx context.Context, alias StoredKMSAlias) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO kms_aliases (alias_name, target_key_id, arn, created_at)
VALUES (?, ?, ?, ?)`,
		alias.AliasName, alias.TargetKeyID, alias.ARN, alias.CreatedAt,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrKMSAliasAlreadyExists
	}
	return err
}

func scanKMSAlias(row scanner) (*StoredKMSAlias, error) {
	var alias StoredKMSAlias
	if err := row.Scan(&alias.AliasName, &alias.TargetKeyID, &alias.ARN, &alias.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrKMSAliasNotFound
		}
		return nil, err
	}
	return &alias, nil
}

func (s *SQLiteStore) UpdateAlias(ctx context.Context, aliasName, targetKeyID string) error {
	name := normalizeAliasName(aliasName)
	res, err := s.db.ExecContext(ctx, `UPDATE kms_aliases SET target_key_id = ? WHERE alias_name = ?`, targetKeyID, name)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrKMSAliasNotFound
	}
	return nil
}

func (s *SQLiteStore) GetAlias(ctx context.Context, aliasName string) (*StoredKMSAlias, error) {
	name := normalizeAliasName(aliasName)
	row := s.db.QueryRowContext(ctx, `
SELECT alias_name, target_key_id, arn, created_at FROM kms_aliases WHERE alias_name = ?`, name)
	return scanKMSAlias(row)
}

func (s *SQLiteStore) DeleteAlias(ctx context.Context, aliasName string) error {
	name := normalizeAliasName(aliasName)
	res, err := s.db.ExecContext(ctx, `DELETE FROM kms_aliases WHERE alias_name = ?`, name)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrKMSAliasNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteKey(ctx context.Context, keyIDOrARN string) error {
	key, err := s.GetKey(ctx, keyIDOrARN)
	if err != nil {
		return err
	}
	aliases, err := s.ListAliases(ctx, key.KeyID)
	if err != nil {
		return err
	}
	if len(aliases) > 0 {
		return ErrKMSKeyHasAliases
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM kms_keys WHERE key_id = ?`, key.KeyID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrKMSKeyNotFound
	}
	return nil
}

func (s *SQLiteStore) ListAliases(ctx context.Context, keyID string) ([]StoredKMSAlias, error) {
	query := `SELECT alias_name, target_key_id, arn, created_at FROM kms_aliases`
	var args []any
	if strings.TrimSpace(keyID) != "" {
		query += ` WHERE target_key_id = ?`
		args = append(args, strings.TrimSpace(keyID))
	}
	query += ` ORDER BY alias_name`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredKMSAlias
	for rows.Next() {
		alias, err := scanKMSAlias(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *alias)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) ClearKMS(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM kms_aliases`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM kms_keys`); err != nil {
		return err
	}
	return tx.Commit()
}

func normalizeAliasName(name string) string {
	name = strings.TrimSpace(name)
	if !strings.HasPrefix(strings.ToLower(name), "alias/") {
		return "alias/" + strings.TrimPrefix(name, "alias/")
	}
	return name
}
