package state

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
)

// ListBuckets returns all bucket metadata rows ordered by name.
func (s *SQLiteStore) ListBuckets(ctx context.Context) ([]S3Bucket, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT name, created_at FROM s3_buckets ORDER BY name`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var buckets []S3Bucket
	for rows.Next() {
		var name, created string
		if err := rows.Scan(&name, &created); err != nil {
			return nil, err
		}
		ts, err := parseSQLiteTime(created)
		if err != nil {
			return nil, err
		}
		buckets = append(buckets, S3Bucket{Name: name, CreatedAt: ts.UTC()})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return buckets, nil
}

// S3DataDir returns the filesystem root for object keys ({dataDir}/{bucket}/...).
func (s *SQLiteStore) S3DataDir() string {
	if s.s3DataDir != "" {
		return s.s3DataDir
	}
	return filepath.Join(filepath.Dir(s.statePath), "s3")
}

// EnsureS3Layout creates the on-disk object store root if missing.
func (s *SQLiteStore) EnsureS3Layout(ctx context.Context) error {
	if err := os.MkdirAll(s.S3DataDir(), 0o755); err != nil {
		return err
	}
	s.s3LayoutOnce.Do(func() {
		if err := s.s3MaybeMigrateLinuxLiteralLayout(ctx); err != nil {
			slog.Error("s3: linux literal path migration failed", "error", err)
		}
	})
	return nil
}

// ClearS3 removes bucket and object metadata plus on-disk object files.
func (s *SQLiteStore) ClearS3(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM s3_multipart_parts`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM s3_multipart_uploads`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM s3_objects`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM s3_buckets`); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := os.RemoveAll(s.S3DataDir()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
