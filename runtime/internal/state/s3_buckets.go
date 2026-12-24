package state

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// GetBucket loads bucket metadata by name.
func (s *SQLiteStore) GetBucket(ctx context.Context, name string) (*S3Bucket, error) {
	var created string
	err := s.db.QueryRowContext(ctx,
		`SELECT created_at FROM s3_buckets WHERE name = ?`, name,
	).Scan(&created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrS3BucketNotFound
	}
	if err != nil {
		return nil, err
	}
	ts, err := parseSQLiteTime(created)
	if err != nil {
		return nil, err
	}
	return &S3Bucket{Name: name, CreatedAt: ts.UTC()}, nil
}

// CreateBucket registers bucket metadata and creates the on-disk prefix directory.
// Existing buckets owned by this store are returned without error (idempotent).
func (s *SQLiteStore) CreateBucket(ctx context.Context, name string) (S3Bucket, error) {
	if err := validateS3BucketStorageName(name); err != nil {
		return S3Bucket{}, err
	}
	if existing, err := s.GetBucket(ctx, name); err == nil {
		return *existing, nil
	} else if !errors.Is(err, ErrS3BucketNotFound) {
		return S3Bucket{}, err
	}

	if err := s.EnsureS3Layout(ctx); err != nil {
		return S3Bucket{}, err
	}
	bucketDir := filepath.Join(s.S3DataDir(), name)
	if err := os.MkdirAll(bucketDir, 0o755); err != nil {
		return S3Bucket{}, err
	}

	now := time.Now().UTC()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO s3_buckets (name, created_at) VALUES (?, ?)`,
		name, now.Format(time.RFC3339Nano),
	)
	if err != nil {
		if isUniqueViolation(err) {
			existing, getErr := s.GetBucket(ctx, name)
			if getErr != nil {
				return S3Bucket{}, err
			}
			return *existing, nil
		}
		return S3Bucket{}, err
	}
	return S3Bucket{Name: name, CreatedAt: now}, nil
}

// DeleteBucket removes bucket metadata when the on-disk prefix is empty.
func (s *SQLiteStore) DeleteBucket(ctx context.Context, name string) error {
	if _, err := s.GetBucket(ctx, name); err != nil {
		return err
	}

	bucketDir := filepath.Join(s.S3DataDir(), name)
	empty, err := s3BucketDirEmpty(bucketDir)
	if err != nil {
		return err
	}
	if !empty {
		return ErrS3BucketNotEmpty
	}

	res, err := s.db.ExecContext(ctx, `DELETE FROM s3_buckets WHERE name = ?`, name)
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

	if err := os.Remove(bucketDir); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func s3BucketDirEmpty(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return len(entries) == 0, nil
}

func validateS3BucketStorageName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrS3InvalidBucketName
	}
	if strings.Contains(name, "..") || strings.Contains(name, "/") || strings.Contains(name, `\`) {
		return ErrS3InvalidBucketName
	}
	if strings.EqualFold(name, "_blobs") {
		return ErrS3InvalidBucketName
	}
	return nil
}

func parseSQLiteTime(raw string) (time.Time, error) {
	ts, err := time.Parse(time.RFC3339Nano, raw)
	if err == nil {
		return ts, nil
	}
	return time.Parse("2006-01-02 15:04:05", raw)
}
