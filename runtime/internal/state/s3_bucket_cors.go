package state

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

func (s *SQLiteStore) GetBucketCORS(ctx context.Context, bucket string) ([]S3CORSRule, error) {
	var raw sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT cors_json FROM s3_buckets WHERE name = ?`, bucket,
	).Scan(&raw)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrS3BucketNotFound
		}
		return nil, err
	}
	if !raw.Valid || raw.String == "" {
		return nil, ErrS3CORSNotFound
	}
	var rules []S3CORSRule
	if err := json.Unmarshal([]byte(raw.String), &rules); err != nil {
		return nil, err
	}
	return rules, nil
}

func (s *SQLiteStore) PutBucketCORS(ctx context.Context, bucket string, rules []S3CORSRule) error {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return err
	}
	encoded, err := json.Marshal(rules)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE s3_buckets SET cors_json = ? WHERE name = ?`, string(encoded), bucket,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrS3BucketNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteBucketCORS(ctx context.Context, bucket string) error {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE s3_buckets SET cors_json = NULL WHERE name = ?`, bucket,
	)
	return err
}
