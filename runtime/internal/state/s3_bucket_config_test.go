package state

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
)

func openS3ConfigStore(t *testing.T) *SQLiteStore {
	t.Helper()
	store, err := OpenSQLite(config.State{
		Driver: "sqlite",
		Path:   filepath.Join(t.TempDir(), "state.db"),
	})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestS3Store_bucketConfig_roundTrip(t *testing.T) {
	t.Parallel()
	store := openS3ConfigStore(t)
	ctx := context.Background()
	if _, err := store.CreateBucket(ctx, "state-bucket"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}

	if status, err := store.GetBucketVersioning(ctx, "state-bucket"); err != nil || status != "" {
		t.Fatalf("GetBucketVersioning unset: status=%q err=%v", status, err)
	}
	if err := store.PutBucketVersioning(ctx, "state-bucket", "Enabled"); err != nil {
		t.Fatalf("PutBucketVersioning: %v", err)
	}
	if status, err := store.GetBucketVersioning(ctx, "state-bucket"); err != nil || status != "Enabled" {
		t.Fatalf("GetBucketVersioning: status=%q err=%v", status, err)
	}

	if _, err := store.GetBucketEncryption(ctx, "state-bucket"); !errors.Is(err, ErrS3EncryptionNotFound) {
		t.Fatalf("GetBucketEncryption unset: %v", err)
	}
	enc := S3BucketEncryptionConfiguration{SSEAlgorithm: "AES256", BucketKeyEnabled: true}
	if err := store.PutBucketEncryption(ctx, "state-bucket", enc); err != nil {
		t.Fatalf("PutBucketEncryption: %v", err)
	}
	gotEnc, err := store.GetBucketEncryption(ctx, "state-bucket")
	if err != nil || gotEnc != enc {
		t.Fatalf("GetBucketEncryption: %+v err=%v", gotEnc, err)
	}

	if _, err := store.GetBucketLifecycle(ctx, "state-bucket"); !errors.Is(err, ErrS3LifecycleNotFound) {
		t.Fatalf("GetBucketLifecycle unset: %v", err)
	}
	life := `<LifecycleConfiguration><Rule><ID>cleanup</ID><Status>Enabled</Status></Rule></LifecycleConfiguration>`
	if err := store.PutBucketLifecycle(ctx, "state-bucket", life); err != nil {
		t.Fatalf("PutBucketLifecycle: %v", err)
	}
	if got, err := store.GetBucketLifecycle(ctx, "state-bucket"); err != nil || got != life {
		t.Fatalf("GetBucketLifecycle: %q err=%v", got, err)
	}
	if err := store.DeleteBucketLifecycle(ctx, "state-bucket"); err != nil {
		t.Fatalf("DeleteBucketLifecycle: %v", err)
	}
	if _, err := store.GetBucketLifecycle(ctx, "state-bucket"); !errors.Is(err, ErrS3LifecycleNotFound) {
		t.Fatalf("GetBucketLifecycle after delete: %v", err)
	}
	if err := store.DeleteBucketEncryption(ctx, "state-bucket"); err != nil {
		t.Fatalf("DeleteBucketEncryption: %v", err)
	}
	if _, err := store.GetBucketEncryption(ctx, "state-bucket"); !errors.Is(err, ErrS3EncryptionNotFound) {
		t.Fatalf("GetBucketEncryption after delete: %v", err)
	}

	if _, err := store.GetBucketTagging(ctx, "state-bucket"); !errors.Is(err, ErrS3TagSetNotFound) {
		t.Fatalf("GetBucketTagging unset: %v", err)
	}
	tags := []S3BucketTag{{Key: "Purpose", Value: "terraform-state-storage"}}
	if err := store.PutBucketTagging(ctx, "state-bucket", tags); err != nil {
		t.Fatalf("PutBucketTagging: %v", err)
	}
	gotTags, err := store.GetBucketTagging(ctx, "state-bucket")
	if err != nil || len(gotTags) != 1 || gotTags[0] != tags[0] {
		t.Fatalf("GetBucketTagging: %+v err=%v", gotTags, err)
	}
	if err := store.DeleteBucketTagging(ctx, "state-bucket"); err != nil {
		t.Fatalf("DeleteBucketTagging: %v", err)
	}
	if _, err := store.GetBucketTagging(ctx, "state-bucket"); !errors.Is(err, ErrS3TagSetNotFound) {
		t.Fatalf("GetBucketTagging after delete: %v", err)
	}

	if _, err := store.GetBucketCORS(ctx, "state-bucket"); !errors.Is(err, ErrS3CORSNotFound) {
		t.Fatalf("GetBucketCORS unset: %v", err)
	}
	maxAge := 3000
	rules := []S3CORSRule{{
		AllowedOrigins: []string{"https://example.com"},
		AllowedMethods: []string{"GET", "PUT"},
		AllowedHeaders: []string{"*"},
		MaxAgeSeconds:  &maxAge,
	}}
	if err := store.PutBucketCORS(ctx, "state-bucket", rules); err != nil {
		t.Fatalf("PutBucketCORS: %v", err)
	}
	gotRules, err := store.GetBucketCORS(ctx, "state-bucket")
	if err != nil || len(gotRules) != 1 || gotRules[0].AllowedOrigins[0] != "https://example.com" || gotRules[0].MaxAgeSeconds == nil || *gotRules[0].MaxAgeSeconds != 3000 {
		t.Fatalf("GetBucketCORS: %+v err=%v", gotRules, err)
	}
	if err := store.DeleteBucketCORS(ctx, "state-bucket"); err != nil {
		t.Fatalf("DeleteBucketCORS: %v", err)
	}
	if _, err := store.GetBucketCORS(ctx, "state-bucket"); !errors.Is(err, ErrS3CORSNotFound) {
		t.Fatalf("GetBucketCORS after delete: %v", err)
	}
}

func TestS3Store_bucketConfig_missingBucket(t *testing.T) {
	t.Parallel()
	store := openS3ConfigStore(t)
	ctx := context.Background()
	if err := store.PutBucketVersioning(ctx, "missing", "Enabled"); !errors.Is(err, ErrS3BucketNotFound) {
		t.Fatalf("PutBucketVersioning missing: %v", err)
	}
}
