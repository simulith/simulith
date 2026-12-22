package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func (s *SQLiteStore) PutEC2KeyPair(ctx context.Context, kp StoredEC2KeyPair) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO ec2_key_pairs (key_name, key_pair_id, key_fingerprint, public_key_openssh, created_at)
VALUES (?, ?, ?, ?, ?)`,
		kp.KeyName, kp.KeyPairID, kp.KeyFingerprint, kp.PublicKeyOpenSSH, kp.CreatedAt,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrEC2KeyPairExists
		}
		return err
	}
	return nil
}

func (s *SQLiteStore) GetEC2KeyPair(ctx context.Context, keyName string) (*StoredEC2KeyPair, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT key_name, key_pair_id, key_fingerprint, public_key_openssh, created_at
FROM ec2_key_pairs WHERE key_name = ?`, keyName)
	var kp StoredEC2KeyPair
	if err := row.Scan(&kp.KeyName, &kp.KeyPairID, &kp.KeyFingerprint, &kp.PublicKeyOpenSSH, &kp.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEC2KeyPairNotFound
		}
		return nil, err
	}
	return &kp, nil
}

func (s *SQLiteStore) ListEC2KeyPairs(ctx context.Context, names []string) ([]StoredEC2KeyPair, error) {
	q := `SELECT key_name, key_pair_id, key_fingerprint, public_key_openssh, created_at FROM ec2_key_pairs`
	var args []any
	if len(names) > 0 {
		q += " WHERE key_name IN (" + sqlPlaceholders(len(names)) + ")"
		for _, n := range names {
			args = append(args, n)
		}
	}
	q += " ORDER BY key_name"
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEC2KeyPair
	for rows.Next() {
		var kp StoredEC2KeyPair
		if err := rows.Scan(&kp.KeyName, &kp.KeyPairID, &kp.KeyFingerprint, &kp.PublicKeyOpenSSH, &kp.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, kp)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) DeleteEC2KeyPair(ctx context.Context, keyName string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ec2_key_pairs WHERE key_name = ?`, keyName)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrEC2KeyPairNotFound
	}
	return nil
}