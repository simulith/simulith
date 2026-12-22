package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// CreateSecret inserts a secret row.
func (s *SQLiteStore) CreateSecret(ctx context.Context, secret StoredSecret) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO secretsmanager_secrets (arn, name, secret_string, description, version_id, kms_key_id, tags_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		secret.ARN, secret.Name, secret.SecretString, secret.Description, secret.VersionID, secret.KmsKeyId, secret.TagsJSON, secret.CreatedAt,
	)
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return err
	}
	return err
}

// GetSecretByName loads a secret by name.
func (s *SQLiteStore) GetSecretByName(ctx context.Context, name string) (*StoredSecret, error) {
	return s.scanSecret(s.db.QueryRowContext(ctx, `
SELECT arn, name, secret_string, description, version_id, kms_key_id, tags_json, created_at
FROM secretsmanager_secrets WHERE name = ?`, name))
}

// GetSecretByARN loads a secret by ARN.
func (s *SQLiteStore) GetSecretByARN(ctx context.Context, arn string) (*StoredSecret, error) {
	return s.scanSecret(s.db.QueryRowContext(ctx, `
SELECT arn, name, secret_string, description, version_id, kms_key_id, tags_json, created_at
FROM secretsmanager_secrets WHERE arn = ?`, arn))
}

// ListSecrets returns all secrets sorted by name.
func (s *SQLiteStore) ListSecrets(ctx context.Context) ([]StoredSecret, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT arn, name, secret_string, description, version_id, kms_key_id, tags_json, created_at
FROM secretsmanager_secrets ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredSecret
	for rows.Next() {
		sec, err := scanSecretRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sec)
	}
	return out, rows.Err()
}

// UpdateSecretValue updates secret payload and version metadata.
func (s *SQLiteStore) UpdateSecretValue(ctx context.Context, nameOrARN, secretString, versionID, changedAt string) error {
	res, err := s.db.ExecContext(ctx, `
UPDATE secretsmanager_secrets
SET secret_string = ?, version_id = ?, created_at = ?
WHERE name = ? OR arn = ?`,
		secretString, versionID, changedAt, nameOrARN, nameOrARN,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrSecretNotFound
	}
	return nil
}

// UpdateSecretTags replaces tags_json for a secret by ARN.
func (s *SQLiteStore) UpdateSecretTags(ctx context.Context, arn, tagsJSON string) error {
	if strings.TrimSpace(tagsJSON) == "" {
		tagsJSON = "{}"
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE secretsmanager_secrets SET tags_json = ? WHERE arn = ?`, tagsJSON, arn)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrSecretNotFound
	}
	return nil
}

// DeleteSecret removes a secret by name or ARN. Returns false if not found.
func (s *SQLiteStore) DeleteSecret(ctx context.Context, nameOrARN string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
DELETE FROM secretsmanager_secrets WHERE name = ? OR arn = ?`, nameOrARN, nameOrARN)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// ClearSecretsManager removes all secret rows.
func (s *SQLiteStore) ClearSecretsManager(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM secretsmanager_secrets`)
	return err
}

func (s *SQLiteStore) scanSecret(row *sql.Row) (*StoredSecret, error) {
	sec, err := scanSecretRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSecretNotFound
	}
	if err != nil {
		return nil, err
	}
	return &sec, nil
}

func scanSecretRow(scanner interface {
	Scan(dest ...any) error
}) (StoredSecret, error) {
	var sec StoredSecret
	err := scanner.Scan(&sec.ARN, &sec.Name, &sec.SecretString, &sec.Description, &sec.VersionID, &sec.KmsKeyId, &sec.TagsJSON, &sec.CreatedAt)
	return sec, err
}
