package state

import (
	"context"
	"database/sql"
	"encoding/json"
)

// GetBucketNotificationConfiguration returns stored notification config for a bucket.
func (s *SQLiteStore) GetBucketNotificationConfiguration(ctx context.Context, bucket string) (S3NotificationConfiguration, error) {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return S3NotificationConfiguration{}, err
	}
	var raw sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT notification_json FROM s3_buckets WHERE name = ?`, bucket,
	).Scan(&raw)
	if err != nil {
		return S3NotificationConfiguration{}, err
	}
	if !raw.Valid || raw.String == "" {
		return S3NotificationConfiguration{}, nil
	}
	var cfg S3NotificationConfiguration
	if err := json.Unmarshal([]byte(raw.String), &cfg); err != nil {
		return S3NotificationConfiguration{}, err
	}
	return cfg, nil
}

// PutBucketNotificationConfiguration replaces notification config for a bucket.
func (s *SQLiteStore) PutBucketNotificationConfiguration(ctx context.Context, bucket string, cfg S3NotificationConfiguration) error {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return err
	}
	var payload sql.NullString
	if len(cfg.LambdaFunctionConfigurations) > 0 || len(cfg.TopicConfigurations) > 0 {
		b, err := json.Marshal(cfg)
		if err != nil {
			return err
		}
		payload = sql.NullString{String: string(b), Valid: true}
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE s3_buckets SET notification_json = ? WHERE name = ?`,
		payload, bucket,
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
