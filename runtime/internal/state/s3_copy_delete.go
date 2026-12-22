package state

import (
	"context"
	"fmt"
)

const maxDeleteObjectsKeys = 1000

// CopyObject copies a single-part object from src to dest (same or different bucket).
func (s *SQLiteStore) CopyObject(ctx context.Context, destBucket, destKey, srcBucket, srcKey string) (S3Object, error) {
	srcObj, body, err := s.GetObject(ctx, srcBucket, srcKey)
	if err != nil {
		return S3Object{}, err
	}
	return s.PutObject(ctx, destBucket, destKey, body, srcObj.ContentType)
}

// DeleteObjects removes up to maxDeleteObjectsKeys objects. Missing keys are deleted idempotently.
// When VersionID is set, the current object is removed only if the stored version matches.
func (s *SQLiteStore) DeleteObjects(ctx context.Context, bucket string, objects []S3DeleteObject) ([]S3DeleteObject, error) {
	if len(objects) > maxDeleteObjectsKeys {
		return nil, fmt.Errorf("too many keys: max %d", maxDeleteObjectsKeys)
	}
	if _, err := s.GetBucket(ctx, bucket); err != nil {
		return nil, err
	}

	deleted := make([]S3DeleteObject, 0, len(objects))
	for _, obj := range objects {
		key, err := normalizeObjectKey(obj.Key)
		if err != nil {
			return deleted, err
		}
		if err := s.deleteObject(ctx, bucket, key, obj.VersionID); err != nil {
			return deleted, err
		}
		deleted = append(deleted, S3DeleteObject{Key: key, VersionID: obj.VersionID})
	}
	return deleted, nil
}
