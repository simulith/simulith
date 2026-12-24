package state

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
)

func openS3TestStore(t *testing.T) *SQLiteStore {
	t.Helper()
	store, err := OpenSQLite(config.State{
		Driver: "sqlite",
		Path:   filepath.Join(t.TempDir(), "state.db"),
	})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.EnsureS3Layout(context.Background()); err != nil {
		t.Fatalf("EnsureS3Layout: %v", err)
	}
	return store
}

func TestS3Store_createListDeleteBucket(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)

	created, err := store.CreateBucket(ctx, "my-bucket")
	if err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	if created.Name != "my-bucket" {
		t.Fatalf("name = %q", created.Name)
	}
	if _, err := os.Stat(filepath.Join(store.S3DataDir(), "my-bucket")); err != nil {
		t.Fatalf("bucket dir: %v", err)
	}

	again, err := store.CreateBucket(ctx, "my-bucket")
	if err != nil {
		t.Fatalf("CreateBucket idempotent: %v", err)
	}
	if !again.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("idempotent create changed CreatedAt")
	}

	buckets, err := store.ListBuckets(ctx)
	if err != nil {
		t.Fatalf("ListBuckets: %v", err)
	}
	if len(buckets) != 1 || buckets[0].Name != "my-bucket" {
		t.Fatalf("ListBuckets = %+v", buckets)
	}

	if err := store.DeleteBucket(ctx, "my-bucket"); err != nil {
		t.Fatalf("DeleteBucket: %v", err)
	}
	buckets, err = store.ListBuckets(ctx)
	if err != nil {
		t.Fatalf("ListBuckets after delete: %v", err)
	}
	if len(buckets) != 0 {
		t.Fatalf("expected empty list, got %+v", buckets)
	}
}

func TestS3Store_deleteBucket_notFound(t *testing.T) {
	t.Parallel()
	store := openS3TestStore(t)
	if err := store.DeleteBucket(context.Background(), "missing"); err != ErrS3BucketNotFound {
		t.Fatalf("err = %v, want ErrS3BucketNotFound", err)
	}
}

func TestS3Store_createBucket_rejectsUnsafeName(t *testing.T) {
	t.Parallel()
	store := openS3TestStore(t)
	for _, name := range []string{"", "..", "foo/bar", `_blobs`, `bad..name`} {
		if _, err := store.CreateBucket(context.Background(), name); err != ErrS3InvalidBucketName {
			t.Fatalf("CreateBucket(%q) err = %v, want ErrS3InvalidBucketName", name, err)
		}
	}
}

func TestS3Store_deleteBucket_notEmpty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)

	if _, err := store.CreateBucket(ctx, "full"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	obj := filepath.Join(store.S3DataDir(), "full", "key.txt")
	if err := os.WriteFile(obj, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if err := store.DeleteBucket(ctx, "full"); err != ErrS3BucketNotEmpty {
		t.Fatalf("err = %v, want ErrS3BucketNotEmpty", err)
	}
}
