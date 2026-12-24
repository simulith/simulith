//go:build !windows

package state

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
)

// s3MaybeMigrateLinuxLiteralLayout renames v0.407.0 percent-encoded object files to literal
// v0.406.2 paths when safe. Individual failures are skipped (reads still use dual-path resolve).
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
		s.s3TryMigrateOneLinuxLiteralObject(dataDir, bucket, key)
	}
	return rows.Err()
}

func (s *SQLiteStore) s3TryMigrateOneLinuxLiteralObject(dataDir, bucket, key string) {
	enc, err := s3ObjectPathEncoded(dataDir, bucket, key)
	if err != nil {
		return
	}
	leg, err := s3ObjectPathLegacy(dataDir, bucket, key)
	if err != nil {
		return
	}
	if enc == leg {
		return
	}
	encInfo, err := os.Stat(enc)
	if err != nil || encInfo.IsDir() {
		return
	}
	if st, err := os.Stat(leg); err == nil {
		if st.IsDir() {
			return
		}
		return
	}
	bucketDir := filepath.Join(dataDir, bucket)
	if err := s3MkdirAllForObjectFile(filepath.Dir(leg)); err != nil {
		slog.Warn("s3: skip linux literal path migration", "bucket", bucket, "key", key, "error", err)
		return
	}
	if err := os.Rename(enc, leg); err != nil {
		slog.Warn("s3: skip linux literal path migration", "bucket", bucket, "key", key, "error", err)
		return
	}
	s3PruneEmptyDirs(filepath.Dir(enc), bucketDir)
}

// s3MkdirAllForObjectFile creates parent directories unless a path component is a regular file.
func s3MkdirAllForObjectFile(dir string) error {
	dir = filepath.Clean(dir)
	if dir == "." || dir == "" || dir == string(filepath.Separator) {
		return nil
	}
	parent := filepath.Dir(dir)
	if parent == dir {
		return nil
	}
	if err := s3MkdirAllForObjectFile(parent); err != nil {
		return err
	}
	if st, err := os.Stat(dir); err == nil {
		if st.IsDir() {
			return nil
		}
		return errors.New("path component is not a directory")
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.Mkdir(dir, 0o755)
}