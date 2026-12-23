package state

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const defaultObjectContentType = "application/octet-stream"

func newS3VersionID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (s *SQLiteStore) nextObjectVersionID(ctx context.Context, bucket string) (string, error) {
	status, err := s.GetBucketVersioning(ctx, bucket)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(strings.TrimSpace(status), "Enabled") {
		return S3NullVersionID, nil
	}
	return newS3VersionID()
}

func s3VersionIDMatches(stored, requested string) bool {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return true
	}
	stored = strings.TrimSpace(stored)
	if stored == "" {
		stored = S3NullVersionID
	}
	return stored == requested
}

func (s *SQLiteStore) upsertObjectMetadata(ctx context.Context, bucket, key, contentType, etag string, size int64, now time.Time) (string, error) {
	versionID, err := s.nextObjectVersionID(ctx, bucket)
	if err != nil {
		return "", err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO s3_objects (bucket, object_key, content_type, etag, size, updated_at, version_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(bucket, object_key) DO UPDATE SET
		   content_type = excluded.content_type,
		   etag = excluded.etag,
		   size = excluded.size,
		   updated_at = excluded.updated_at,
		   version_id = excluded.version_id`,
		bucket, key, contentType, etag, size, now.Format(time.RFC3339Nano), versionID,
	)
	if err != nil {
		return "", err
	}
	return versionID, nil
}

// PutObject stores object bytes on disk and upserts metadata.
func (s *SQLiteStore) PutObject(ctx context.Context, bucket, key string, body []byte, contentType string) (S3Object, error) {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return S3Object{}, err
	}
	key, err := normalizeObjectKey(key)
	if err != nil {
		return S3Object{}, err
	}
	if err := s.EnsureS3Layout(ctx); err != nil {
		return S3Object{}, err
	}

	objectPath, err := s3ObjectPath(s.S3DataDir(), bucket, key)
	if err != nil {
		return S3Object{}, err
	}
	if err := os.MkdirAll(filepath.Dir(objectPath), 0o755); err != nil {
		return S3Object{}, err
	}
	if err := os.WriteFile(objectPath, body, 0o644); err != nil {
		return S3Object{}, err
	}

	if strings.TrimSpace(contentType) == "" {
		contentType = defaultObjectContentType
	}
	sum := md5.Sum(body)
	etag := hex.EncodeToString(sum[:])
	now := time.Now().UTC()

	versionID, err := s.upsertObjectMetadata(ctx, bucket, key, contentType, etag, int64(len(body)), now)
	if err != nil {
		return S3Object{}, err
	}

	return S3Object{
		Bucket:      bucket,
		Key:         key,
		ContentType: contentType,
		ETag:        etag,
		Size:        int64(len(body)),
		UpdatedAt:   now,
		VersionID:   versionID,
	}, nil
}

// GetObject loads object metadata and bytes.
func (s *SQLiteStore) GetObject(ctx context.Context, bucket, key string) (S3Object, []byte, error) {
	obj, err := s.HeadObject(ctx, bucket, key)
	if err != nil {
		return S3Object{}, nil, err
	}
	body, err := readS3ObjectBytes(s.S3DataDir(), bucket, obj.Key)
	if err != nil {
		return S3Object{}, nil, err
	}
	return obj, body, nil
}

// HeadObject returns object metadata without reading the full body.
func (s *SQLiteStore) HeadObject(ctx context.Context, bucket, key string) (S3Object, error) {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return S3Object{}, err
	}
	key, err := normalizeObjectKey(key)
	if err != nil {
		return S3Object{}, err
	}

	var contentType, etag, updated, versionID string
	var size int64
	err = s.db.QueryRowContext(ctx,
		`SELECT content_type, etag, size, updated_at, version_id FROM s3_objects WHERE bucket = ? AND object_key = ?`,
		bucket, key,
	).Scan(&contentType, &etag, &size, &updated, &versionID)
	if errors.Is(err, sql.ErrNoRows) {
		return S3Object{}, ErrS3ObjectNotFound
	}
	if err != nil {
		return S3Object{}, err
	}
	ts, err := parseSQLiteTime(updated)
	if err != nil {
		return S3Object{}, err
	}
	if strings.TrimSpace(versionID) == "" {
		versionID = S3NullVersionID
	}
	return S3Object{
		Bucket:      bucket,
		Key:         key,
		ContentType: contentType,
		ETag:        etag,
		Size:        size,
		UpdatedAt:   ts.UTC(),
		VersionID:   versionID,
	}, nil
}

// DeleteObject removes object metadata and the on-disk file. Missing objects are not an error.
func (s *SQLiteStore) DeleteObject(ctx context.Context, bucket, key string) error {
	return s.deleteObject(ctx, bucket, key, "")
}

func (s *SQLiteStore) deleteObject(ctx context.Context, bucket, key, versionID string) error {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return err
	}
	key, err := normalizeObjectKey(key)
	if err != nil {
		return err
	}

	if strings.TrimSpace(versionID) != "" {
		obj, err := s.HeadObject(ctx, bucket, key)
		if errors.Is(err, ErrS3ObjectNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if !s3VersionIDMatches(obj.VersionID, versionID) {
			return nil
		}
	}

	_, err = s.db.ExecContext(ctx,
		`DELETE FROM s3_objects WHERE bucket = ? AND object_key = ?`,
		bucket, key,
	)
	if err != nil {
		return err
	}

	if err := removeS3ObjectFiles(s.S3DataDir(), bucket, key); err != nil {
		return err
	}
	return nil
}

func normalizeObjectKey(key string) (string, error) {
	key = strings.TrimSpace(key)
	key = strings.TrimPrefix(key, "/")
	if key == "" {
		return "", ErrS3InvalidObjectKey
	}
	if strings.Contains(key, "\\") {
		return "", ErrS3InvalidObjectKey
	}
	for _, part := range strings.Split(key, "/") {
		if part == ".." || part == "." {
			return "", ErrS3InvalidObjectKey
		}
	}
	return key, nil
}

func s3ObjectPath(dataDir, bucket, key string) (string, error) {
	return s3ObjectPathWithEncoding(dataDir, bucket, key, true)
}

func s3ObjectPathLegacy(dataDir, bucket, key string) (string, error) {
	bucketDir := filepath.Join(dataDir, bucket)
	full := filepath.Join(bucketDir, filepath.FromSlash(key))
	return s3ObjectPathValidate(bucketDir, full, key)
}

func s3ObjectPathWithEncoding(dataDir, bucket, key string, encodeSegments bool) (string, error) {
	bucketDir := filepath.Join(dataDir, bucket)
	var parts []string
	for _, seg := range s3SplitKeySegments(key) {
		if encodeSegments {
			seg = s3EncodeDiskSegment(seg)
		}
		parts = append(parts, seg)
	}
	full := filepath.Join(append([]string{bucketDir}, parts...)...)
	return s3ObjectPathValidate(bucketDir, full, key)
}

func s3ObjectPathValidate(bucketDir, full, key string) (string, error) {
	rel, err := filepath.Rel(bucketDir, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: %q", ErrS3InvalidObjectKey, key)
	}
	return full, nil
}

func readS3ObjectBytes(dataDir, bucket, key string) ([]byte, error) {
	candidates := []func() (string, error){
		func() (string, error) { return s3ObjectPath(dataDir, bucket, key) },
		func() (string, error) { return s3ObjectPathLegacy(dataDir, bucket, key) },
	}
	var lastErr error
	for _, pathFn := range candidates {
		objectPath, err := pathFn()
		if err != nil {
			return nil, err
		}
		body, err := os.ReadFile(objectPath)
		if err == nil {
			return body, nil
		}
		if !os.IsNotExist(err) {
			return nil, err
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, ErrS3ObjectNotFound
	}
	return nil, ErrS3ObjectNotFound
}

func removeS3ObjectPath(bucketDir, objectPath string) error {
	err := os.Remove(objectPath)
	if err == nil || os.IsNotExist(err) {
		return nil
	}
	rel, relErr := filepath.Rel(bucketDir, objectPath)
	if relErr == nil && s3KeyRelNotCreatableOnHost(rel) {
		return nil
	}
	return err
}

func s3KeyRelNotCreatableOnHost(rel string) bool {
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		if seg != "" && s3DiskSegmentNeedsEscape(seg) {
			return true
		}
	}
	return false
}

func removeS3ObjectFiles(dataDir, bucket, key string) error {
	bucketDir := filepath.Join(dataDir, bucket)
	seen := make(map[string]struct{})
	var removed string
	for _, pathFn := range []func() (string, error){
		func() (string, error) { return s3ObjectPath(dataDir, bucket, key) },
		func() (string, error) { return s3ObjectPathLegacy(dataDir, bucket, key) },
	} {
		objectPath, err := pathFn()
		if err != nil {
			return err
		}
		if _, ok := seen[objectPath]; ok {
			continue
		}
		seen[objectPath] = struct{}{}
		if err := removeS3ObjectPath(bucketDir, objectPath); err != nil {
			return err
		}
		if removed == "" {
			removed = objectPath
		}
	}
	if removed != "" {
		s3PruneEmptyDirs(filepath.Dir(removed), filepath.Join(dataDir, bucket))
	}
	return nil
}

func s3PruneEmptyDirs(dir, stopAt string) {
	for {
		if dir == stopAt || !strings.HasPrefix(dir, stopAt) {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 0 {
			return
		}
		if err := os.Remove(dir); err != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}
