package state

import (
	"context"
	"database/sql"
	"errors"
)

var ErrS3BucketPolicyNotFound = errors.New("s3 bucket policy not found")

var ErrS3PublicAccessBlockNotFound = errors.New("s3 public access block not configured")

func (s *SQLiteStore) GetBucketPolicy(ctx context.Context, bucket string) (string, error) {
	var policy sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT policy_json FROM s3_buckets WHERE name = ?`, bucket,
	).Scan(&policy)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrS3BucketNotFound
		}
		return "", err
	}
	if !policy.Valid || policy.String == "" {
		return "", ErrS3BucketPolicyNotFound
	}
	return policy.String, nil
}

func (s *SQLiteStore) PutBucketPolicy(ctx context.Context, bucket, policyJSON string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE s3_buckets SET policy_json = ? WHERE name = ?`, policyJSON, bucket,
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

func (s *SQLiteStore) DeleteBucketPolicy(ctx context.Context, bucket string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE s3_buckets SET policy_json = NULL WHERE name = ?`, bucket,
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

func (s *SQLiteStore) GetPublicAccessBlock(ctx context.Context, bucket string) (S3PublicAccessBlockConfiguration, error) {
	var raw sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT public_access_block_json FROM s3_buckets WHERE name = ?`, bucket,
	).Scan(&raw)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return S3PublicAccessBlockConfiguration{}, ErrS3BucketNotFound
		}
		return S3PublicAccessBlockConfiguration{}, err
	}
	if !raw.Valid || raw.String == "" {
		return S3PublicAccessBlockConfiguration{}, ErrS3PublicAccessBlockNotFound
	}
	return decodePublicAccessBlockJSON(raw.String)
}

func (s *SQLiteStore) PutPublicAccessBlock(ctx context.Context, bucket string, cfg S3PublicAccessBlockConfiguration) error {
	encoded, err := encodePublicAccessBlockJSON(cfg)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE s3_buckets SET public_access_block_json = ? WHERE name = ?`, encoded, bucket,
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

func (s *SQLiteStore) DeletePublicAccessBlock(ctx context.Context, bucket string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE s3_buckets SET public_access_block_json = NULL WHERE name = ?`, bucket,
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
