package state

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
)

const defaultListObjectsMaxKeys = 1000

// S3ListObjectsPage is a paginated ListObjectsV2 result.
type S3ListObjectsPage struct {
	Objects               []S3Object
	IsTruncated           bool
	NextContinuationToken string
	NextKeyMarker         string
}

// ListObjectsV2 returns object metadata in key order with optional prefix filter and pagination.
func (s *SQLiteStore) ListObjectsV2(ctx context.Context, bucket, prefix string, maxKeys int, continuationToken string) (S3ListObjectsPage, error) {
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return S3ListObjectsPage{}, err
	}
	if maxKeys <= 0 {
		maxKeys = defaultListObjectsMaxKeys
	}
	if maxKeys > defaultListObjectsMaxKeys {
		maxKeys = defaultListObjectsMaxKeys
	}

	startAfter, err := decodeContinuationToken(continuationToken)
	if err != nil {
		return S3ListObjectsPage{}, err
	}

	likePrefix := escapeSQLLike(prefix) + "%"
	limit := maxKeys + 1

	query := `SELECT object_key, content_type, etag, size, updated_at, version_id
		FROM s3_objects
		WHERE bucket = ? AND object_key LIKE ? ESCAPE '\'`
	args := []any{bucket, likePrefix}
	if startAfter != "" {
		query += ` AND object_key > ?`
		args = append(args, startAfter)
	}
	query += ` ORDER BY object_key LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return S3ListObjectsPage{}, err
	}
	defer rows.Close()

	var objects []S3Object
	for rows.Next() {
		var key, contentType, etag, updated, versionID string
		var size int64
		if err := rows.Scan(&key, &contentType, &etag, &size, &updated, &versionID); err != nil {
			return S3ListObjectsPage{}, err
		}
		ts, err := parseSQLiteTime(updated)
		if err != nil {
			return S3ListObjectsPage{}, err
		}
		if strings.TrimSpace(versionID) == "" {
			versionID = S3NullVersionID
		}
		objects = append(objects, S3Object{
			Bucket:      bucket,
			Key:         key,
			ContentType: contentType,
			ETag:        etag,
			Size:        size,
			UpdatedAt:   ts.UTC(),
			VersionID:   versionID,
		})
	}
	if err := rows.Err(); err != nil {
		return S3ListObjectsPage{}, err
	}

	page := S3ListObjectsPage{Objects: objects}
	if len(objects) > maxKeys {
		page.IsTruncated = true
		page.Objects = objects[:maxKeys]
		lastKey := page.Objects[len(page.Objects)-1].Key
		page.NextContinuationToken = encodeContinuationToken(lastKey)
		page.NextKeyMarker = lastKey
	}
	return page, nil
}

// ListObjectVersions returns current object versions (last-write-wins: one version per key).
func (s *SQLiteStore) ListObjectVersions(ctx context.Context, bucket, prefix string, maxKeys int, keyMarker string) (S3ListObjectsPage, error) {
	token := ""
	if strings.TrimSpace(keyMarker) != "" {
		token = encodeContinuationToken(strings.TrimSpace(keyMarker))
	}
	return s.ListObjectsV2(ctx, bucket, prefix, maxKeys, token)
}

func encodeContinuationToken(lastKey string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(lastKey))
}

func decodeContinuationToken(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", fmt.Errorf("%w: invalid continuation token", ErrS3InvalidObjectKey)
	}
	return string(raw), nil
}

func escapeSQLLike(prefix string) string {
	var b strings.Builder
	for _, r := range prefix {
		switch r {
		case '%', '_', '\\':
			b.WriteRune('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}
