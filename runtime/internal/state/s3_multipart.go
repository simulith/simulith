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
	"sort"
	"strings"
	"time"
)

const (
	minPartNumber = 1
	maxPartNumber = 10000
)

// CreateMultipartUpload starts a new multipart upload session.
func (s *SQLiteStore) CreateMultipartUpload(ctx context.Context, bucket, key, contentType string) (S3MultipartUpload, error) {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return S3MultipartUpload{}, err
	}
	key, err := normalizeObjectKey(key)
	if err != nil {
		return S3MultipartUpload{}, err
	}
	if strings.TrimSpace(contentType) == "" {
		contentType = defaultObjectContentType
	}
	if err := s.EnsureS3Layout(ctx); err != nil {
		return S3MultipartUpload{}, err
	}

	uploadID, err := newMultipartUploadID()
	if err != nil {
		return S3MultipartUpload{}, err
	}
	now := time.Now().UTC()
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO s3_multipart_uploads (upload_id, bucket, object_key, content_type, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		uploadID, bucket, key, contentType, now.Format(time.RFC3339Nano),
	)
	if err != nil {
		return S3MultipartUpload{}, err
	}
	if err := os.MkdirAll(s3MultipartDir(s.S3DataDir(), uploadID), 0o755); err != nil {
		return S3MultipartUpload{}, err
	}

	return S3MultipartUpload{
		UploadID:    uploadID,
		Bucket:      bucket,
		Key:         key,
		ContentType: contentType,
	}, nil
}

// UploadPart stores one part of an in-progress multipart upload.
func (s *SQLiteStore) UploadPart(ctx context.Context, uploadID string, partNumber int, body []byte) (string, error) {
	upload, err := s.getMultipartUpload(ctx, uploadID)
	if err != nil {
		return "", err
	}
	if partNumber < minPartNumber || partNumber > maxPartNumber {
		return "", ErrS3InvalidPartNumber
	}

	partPath := s3MultipartPartPath(s.S3DataDir(), uploadID, partNumber)
	if err := os.MkdirAll(filepath.Dir(partPath), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(partPath, body, 0o644); err != nil {
		return "", err
	}

	sum := md5.Sum(body)
	etag := hex.EncodeToString(sum[:])
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO s3_multipart_parts (upload_id, part_number, etag, size)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(upload_id, part_number) DO UPDATE SET
		   etag = excluded.etag,
		   size = excluded.size`,
		uploadID, partNumber, etag, len(body),
	)
	if err != nil {
		return "", err
	}
	_ = upload
	return etag, nil
}

// CompleteMultipartUpload assembles uploaded parts into a final object.
func (s *SQLiteStore) CompleteMultipartUpload(ctx context.Context, uploadID string, parts []S3CompletedPart) (S3Object, error) {
	upload, err := s.getMultipartUpload(ctx, uploadID)
	if err != nil {
		return S3Object{}, err
	}
	if len(parts) == 0 {
		return S3Object{}, ErrS3InvalidPart
	}

	sort.Slice(parts, func(i, j int) bool { return parts[i].PartNumber < parts[j].PartNumber })

	var combined []byte
	var md5Binaries [][]byte
	for _, p := range parts {
		if p.PartNumber < minPartNumber || p.PartNumber > maxPartNumber {
			return S3Object{}, ErrS3InvalidPartNumber
		}
		var etag string
		var size int
		err := s.db.QueryRowContext(ctx,
			`SELECT etag, size FROM s3_multipart_parts WHERE upload_id = ? AND part_number = ?`,
			uploadID, p.PartNumber,
		).Scan(&etag, &size)
		if errors.Is(err, sql.ErrNoRows) {
			return S3Object{}, ErrS3InvalidPart
		}
		if err != nil {
			return S3Object{}, err
		}
		if normalizeETag(p.ETag) != etag {
			return S3Object{}, ErrS3InvalidPart
		}

		partPath := s3MultipartPartPath(s.S3DataDir(), uploadID, p.PartNumber)
		body, err := os.ReadFile(partPath)
		if err != nil {
			if os.IsNotExist(err) {
				return S3Object{}, ErrS3InvalidPart
			}
			return S3Object{}, err
		}
		combined = append(combined, body...)
		bin, _ := hex.DecodeString(etag)
		md5Binaries = append(md5Binaries, bin)
	}

	obj, err := s.putObjectWithETag(ctx, upload.Bucket, upload.Key, combined, upload.ContentType, multipartObjectETag(md5Binaries))
	if err != nil {
		return S3Object{}, err
	}
	if err := s.removeMultipartUpload(ctx, uploadID); err != nil {
		return S3Object{}, err
	}
	return obj, nil
}

// AbortMultipartUpload cancels an in-progress upload and removes part data.
func (s *SQLiteStore) AbortMultipartUpload(ctx context.Context, uploadID string) error {
	if _, err := s.getMultipartUpload(ctx, uploadID); err != nil {
		return err
	}
	return s.removeMultipartUpload(ctx, uploadID)
}

func (s *SQLiteStore) getMultipartUpload(ctx context.Context, uploadID string) (S3MultipartUpload, error) {
	uploadID = strings.TrimSpace(uploadID)
	if uploadID == "" {
		return S3MultipartUpload{}, ErrS3UploadNotFound
	}
	var bucket, key, contentType string
	err := s.db.QueryRowContext(ctx,
		`SELECT bucket, object_key, content_type FROM s3_multipart_uploads WHERE upload_id = ?`,
		uploadID,
	).Scan(&bucket, &key, &contentType)
	if errors.Is(err, sql.ErrNoRows) {
		return S3MultipartUpload{}, ErrS3UploadNotFound
	}
	if err != nil {
		return S3MultipartUpload{}, err
	}
	return S3MultipartUpload{
		UploadID:    uploadID,
		Bucket:      bucket,
		Key:         key,
		ContentType: contentType,
	}, nil
}

func (s *SQLiteStore) removeMultipartUpload(ctx context.Context, uploadID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM s3_multipart_parts WHERE upload_id = ?`, uploadID); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM s3_multipart_uploads WHERE upload_id = ?`, uploadID); err != nil {
		return err
	}
	dir := s3MultipartDir(s.S3DataDir(), uploadID)
	if err := os.RemoveAll(dir); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *SQLiteStore) putObjectWithETag(ctx context.Context, bucket, key string, body []byte, contentType, etag string) (S3Object, error) {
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
		VersionID:   versionID,
		UpdatedAt:   now,
	}, nil
}

func newMultipartUploadID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func s3MultipartDir(dataDir, uploadID string) string {
	return filepath.Join(dataDir, ".multipart", uploadID)
}

func s3MultipartPartPath(dataDir, uploadID string, partNumber int) string {
	return filepath.Join(s3MultipartDir(dataDir, uploadID), fmt.Sprintf("part-%05d", partNumber))
}

func multipartObjectETag(partMD5Binaries [][]byte) string {
	h := md5.New()
	for _, b := range partMD5Binaries {
		_, _ = h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil)) + "-" + fmt.Sprintf("%d", len(partMD5Binaries))
}

func normalizeETag(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, `"`)
	return strings.ToLower(raw)
}
