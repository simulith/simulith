//go:build !windows

package state

import (
	"context"
	"os"
	"path/filepath"
)

// s3MaybeMigrateLinuxLiteralLayout renames v0.407.0 percent-encoded object files to literal
// v0.406.2 paths when safe (literal target absent). Idempotent on each EnsureS3Layout (Linux/Docker).
func (s *SQLiteStore) s3MaybeMigrateLinuxLiteralLayout(ctx context.Context) error {
	if s3DiskEncodeSegments() {
		return nil
	}
	dataDir := s.S3DataDir()

	rows, err := s.db.QueryContext(ctx, `SELECT bucket, object_key FROM s3_objects ORDER BY bucket, object_key`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var bucket, key string
		if err := rows.Scan(&bucket, &key); err != nil {
			return err
		}
		enc, err := s3ObjectPathEncoded(dataDir, bucket, key)
		if err != nil {
			continue
		}
		leg, err := s3ObjectPathLegacy(dataDir, bucket, key)
		if err != nil {
			continue
		}
		if enc == leg {
			continue
		}
		if _, err := os.Stat(enc); err != nil {
			continue
		}
		if _, err := os.Stat(leg); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(leg), 0o755); err != nil {
			return err
		}
		if err := os.Rename(enc, leg); err != nil {
			return err
		}
	}
	return rows.Err()
}