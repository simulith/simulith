package state

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

func (s *SQLiteStore) GetBucketVersioning(ctx context.Context, bucket string) (string, error) {
	var raw sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT versioning_status FROM s3_buckets WHERE name = ?`, bucket,
	).Scan(&raw)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrS3BucketNotFound
		}
		return "", err
	}
	if !raw.Valid {
		return "", nil
	}
	return raw.String, nil
}

func (s *SQLiteStore) PutBucketVersioning(ctx context.Context, bucket, status string) error {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE s3_buckets SET versioning_status = ? WHERE name = ?`, status, bucket,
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

func (s *SQLiteStore) GetBucketEncryption(ctx context.Context, bucket string) (S3BucketEncryptionConfiguration, error) {
	var raw sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT encryption_json FROM s3_buckets WHERE name = ?`, bucket,
	).Scan(&raw)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return S3BucketEncryptionConfiguration{}, ErrS3BucketNotFound
		}
		return S3BucketEncryptionConfiguration{}, err
	}
	if !raw.Valid || raw.String == "" {
		return S3BucketEncryptionConfiguration{}, ErrS3EncryptionNotFound
	}
	var cfg S3BucketEncryptionConfiguration
	if err := json.Unmarshal([]byte(raw.String), &cfg); err != nil {
		return S3BucketEncryptionConfiguration{}, err
	}
	return cfg, nil
}

func (s *SQLiteStore) PutBucketEncryption(ctx context.Context, bucket string, cfg S3BucketEncryptionConfiguration) error {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return err
	}
	encoded, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE s3_buckets SET encryption_json = ? WHERE name = ?`, string(encoded), bucket,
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

func (s *SQLiteStore) DeleteBucketEncryption(ctx context.Context, bucket string) error {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE s3_buckets SET encryption_json = NULL WHERE name = ?`, bucket,
	)
	return err
}

func (s *SQLiteStore) GetBucketLifecycle(ctx context.Context, bucket string) (string, error) {
	var raw sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT lifecycle_xml FROM s3_buckets WHERE name = ?`, bucket,
	).Scan(&raw)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrS3BucketNotFound
		}
		return "", err
	}
	if !raw.Valid || raw.String == "" {
		return "", ErrS3LifecycleNotFound
	}
	return raw.String, nil
}

func (s *SQLiteStore) PutBucketLifecycle(ctx context.Context, bucket, xmlBody string) error {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return err
	}
	body := strings.TrimSpace(xmlBody)
	res, err := s.db.ExecContext(ctx,
		`UPDATE s3_buckets SET lifecycle_xml = ? WHERE name = ?`, body, bucket,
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

func (s *SQLiteStore) DeleteBucketLifecycle(ctx context.Context, bucket string) error {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE s3_buckets SET lifecycle_xml = NULL WHERE name = ?`, bucket,
	)
	return err
}

func (s *SQLiteStore) GetBucketTagging(ctx context.Context, bucket string) ([]S3BucketTag, error) {
	var raw sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT tags_json FROM s3_buckets WHERE name = ?`, bucket,
	).Scan(&raw)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrS3BucketNotFound
		}
		return nil, err
	}
	if !raw.Valid || raw.String == "" {
		return nil, ErrS3TagSetNotFound
	}
	var tags []S3BucketTag
	if err := json.Unmarshal([]byte(raw.String), &tags); err != nil {
		return nil, err
	}
	return tags, nil
}

func (s *SQLiteStore) PutBucketTagging(ctx context.Context, bucket string, tags []S3BucketTag) error {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return err
	}
	if tags == nil {
		tags = []S3BucketTag{}
	}
	encoded, err := json.Marshal(tags)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE s3_buckets SET tags_json = ? WHERE name = ?`, string(encoded), bucket,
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

func (s *SQLiteStore) DeleteBucketTagging(ctx context.Context, bucket string) error {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE s3_buckets SET tags_json = NULL WHERE name = ?`, bucket,
	)
	return err
}
