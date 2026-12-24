package state

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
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

	if strings.TrimSpace(contentType) == "" {
		contentType = defaultObjectContentType
	}
	sum := md5.Sum(body)
	etag := hex.EncodeToString(sum[:])
	return s.persistObjectBytes(ctx, bucket, key, body, contentType, etag)
}

// s3TestHookBeforeObjectMetadata is set by tests to simulate failures between data commit and DB upsert.
var s3TestHookBeforeObjectMetadata func() error

func (s *SQLiteStore) persistObjectBytes(ctx context.Context, bucket, key string, body []byte, contentType, etag string) (S3Object, error) {
	if err := s.EnsureS3Layout(ctx); err != nil {
		return S3Object{}, err
	}
	dataDir := s.S3DataDir()
	prior, priorErr := s.HeadObject(ctx, bucket, key)
	objectPath, err := s3ObjectPathWrite(dataDir, bucket, key)
	if err != nil {
		return S3Object{}, err
	}
	if err := s.s3AssertWritePathExclusive(ctx, bucket, key, objectPath); err != nil {
		return S3Object{}, err
	}

	var priorBytes []byte
	var priorResolved string
	if priorErr == nil {
		if p, resolveErr := resolveS3ObjectDiskPath(dataDir, bucket, key, prior.ETag, prior.Size, prior.UpdatedAt); resolveErr == nil {
			priorResolved = p
			priorBytes, _ = os.ReadFile(p)
		}
	}

	tmpPath, err := s3StageObjectFile(objectPath, body)
	if err != nil {
		return S3Object{}, err
	}
	fileCommitted := false
	defer func() {
		if !fileCommitted {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := s3CommitObjectFile(tmpPath, objectPath); err != nil {
		return S3Object{}, err
	}
	fileCommitted = true

	if s3TestHookBeforeObjectMetadata != nil {
		if err := s3TestHookBeforeObjectMetadata(); err != nil {
			s3RollbackObjectFileAfterFailedMetadata(objectPath, priorErr == nil, priorResolved, priorBytes)
			return S3Object{}, err
		}
	}

	now := time.Now().UTC()
	versionID, err := s.upsertObjectMetadata(ctx, bucket, key, contentType, etag, int64(len(body)), now)
	if err != nil {
		s3RollbackObjectFileAfterFailedMetadata(objectPath, priorErr == nil, priorResolved, priorBytes)
		return S3Object{}, err
	}
	if priorErr == nil {
		s.s3RemovePriorAlternateLayouts(ctx, bucket, key, objectPath, prior)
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

func s3RollbackObjectFileAfterFailedMetadata(writePath string, hadPrior bool, priorResolved string, priorBytes []byte) {
	if hadPrior && priorResolved == writePath && len(priorBytes) > 0 {
		_ = os.WriteFile(writePath, priorBytes, 0o644)
		return
	}
	if hadPrior && priorResolved != writePath && priorResolved != "" {
		_ = os.Remove(writePath)
		return
	}
	_ = os.Remove(writePath)
}

// GetObject loads object metadata and bytes.
func (s *SQLiteStore) GetObject(ctx context.Context, bucket, key string) (S3Object, []byte, error) {
	obj, err := s.HeadObject(ctx, bucket, key)
	if err != nil {
		return S3Object{}, nil, err
	}
	body, err := readS3ObjectBytesForETag(s.S3DataDir(), bucket, obj.Key, obj.ETag, obj.Size, obj.UpdatedAt)
	if err != nil {
		return S3Object{}, nil, err
	}
	return obj, body, nil
}

// ReadS3ObjectRange reads a byte subrange from the resolved on-disk object file.
func (s *SQLiteStore) ReadS3ObjectRange(ctx context.Context, bucket string, obj S3Object, start, end int64) ([]byte, error) {
	if end < start || start < 0 {
		return nil, ErrS3ObjectNotFound
	}
	path, err := resolveS3ObjectDiskPath(s.S3DataDir(), bucket, obj.Key, obj.ETag, obj.Size, obj.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return s3ReadFileRange(path, obj.Size, start, end)
}

func s3ReadFileRange(path string, expectSize, start, end int64) ([]byte, error) {
	length := end - start + 1
	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.Open(path)
		if err != nil {
			if os.IsNotExist(err) {
				return nil, ErrS3ObjectNotFound
			}
			return nil, err
		}
		st, statErr := f.Stat()
		if statErr != nil {
			_ = f.Close()
			return nil, statErr
		}
		if st.Size() != expectSize {
			_ = f.Close()
			if attempt == 0 {
				continue
			}
			return nil, ErrS3RangeReadInconsistent
		}
		buf := make([]byte, length)
		n, readErr := f.ReadAt(buf, start)
		_ = f.Close()
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return nil, readErr
		}
		if int64(n) != length {
			if attempt == 0 {
				continue
			}
			return nil, ErrS3RangeReadInconsistent
		}
		return buf, nil
	}
	return nil, ErrS3RangeReadInconsistent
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

	obj, err := s.HeadObject(ctx, bucket, key)
	if errors.Is(err, ErrS3ObjectNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(versionID) != "" && !s3VersionIDMatches(obj.VersionID, versionID) {
		return nil
	}

	_, err = s.db.ExecContext(ctx,
		`DELETE FROM s3_objects WHERE bucket = ? AND object_key = ?`,
		bucket, key,
	)
	if err != nil {
		return err
	}

	if err := s.removeObjectDiskFileIfUnshared(ctx, bucket, obj); err != nil {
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
	return s3ObjectPathWrite(dataDir, bucket, key)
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

func readS3ObjectBytesForETag(dataDir, bucket, key, etag string, size int64, updatedAt time.Time) ([]byte, error) {
	path, err := resolveS3ObjectDiskPath(dataDir, bucket, key, etag, size, updatedAt)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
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

// s3MkdirAllForObjectParent creates parent directories unless a path component is a regular file.
func s3MkdirAllForObjectParent(dir string) error {
	dir = filepath.Clean(dir)
	if dir == "." || dir == "" || dir == string(filepath.Separator) {
		return nil
	}
	parent := filepath.Dir(dir)
	if parent == dir {
		return nil
	}
	if err := s3MkdirAllForObjectParent(parent); err != nil {
		return err
	}
	if st, err := os.Stat(dir); err == nil {
		if st.IsDir() {
			return nil
		}
		return fmt.Errorf("path component is not a directory")
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.Mkdir(dir, 0o755)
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
