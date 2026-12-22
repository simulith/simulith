package state

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
)

func TestS3Store_putGetHeadDeleteObject(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)

	if _, err := store.CreateBucket(ctx, "my-bucket"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}

	put, err := store.PutObject(ctx, "my-bucket", "dir/hello.txt", []byte("hello"), "text/plain")
	if err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	if put.ContentType != "text/plain" || put.Size != 5 || put.ETag == "" {
		t.Fatalf("PutObject metadata = %+v", put)
	}

	head, err := store.HeadObject(ctx, "my-bucket", "dir/hello.txt")
	if err != nil {
		t.Fatalf("HeadObject: %v", err)
	}
	if head.ETag != put.ETag {
		t.Fatalf("HeadObject etag = %q, want %q", head.ETag, put.ETag)
	}

	got, body, err := store.GetObject(ctx, "my-bucket", "dir/hello.txt")
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	if string(body) != "hello" || got.ETag != put.ETag {
		t.Fatalf("GetObject = %+v body=%q", got, body)
	}

	objectPath := filepath.Join(store.S3DataDir(), "my-bucket", "dir", "hello.txt")
	if _, err := os.Stat(objectPath); err != nil {
		t.Fatalf("object file: %v", err)
	}

	if err := store.DeleteObject(ctx, "my-bucket", "dir/hello.txt"); err != nil {
		t.Fatalf("DeleteObject: %v", err)
	}
	if _, err := store.HeadObject(ctx, "my-bucket", "dir/hello.txt"); err != ErrS3ObjectNotFound {
		t.Fatalf("HeadObject after delete = %v", err)
	}
	if err := store.DeleteBucket(ctx, "my-bucket"); err != nil {
		t.Fatalf("DeleteBucket after object delete: %v", err)
	}
}

func TestS3Store_putObject_noSuchBucket(t *testing.T) {
	t.Parallel()
	store := openS3TestStore(t)
	_, err := store.PutObject(context.Background(), "missing", "key", []byte("x"), "")
	if err != ErrS3BucketNotFound {
		t.Fatalf("err = %v, want ErrS3BucketNotFound", err)
	}
}

func TestS3Store_putObject_invalidKey(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	if _, err := store.CreateBucket(ctx, "abc"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	_, err := store.PutObject(ctx, "abc", "../escape", []byte("x"), "")
	if err != ErrS3InvalidObjectKey {
		t.Fatalf("err = %v, want ErrS3InvalidObjectKey", err)
	}
}

func TestS3Store_objectPersistenceSurvivesReopen(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "state.db")

	store, err := OpenSQLite(config.State{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	if _, err := store.CreateBucket(ctx, "persist"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	if _, err := store.PutObject(ctx, "persist", "data.bin", []byte("persisted"), "application/octet-stream"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	store2, err := OpenSQLite(config.State{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("OpenSQLite reopen: %v", err)
	}
	t.Cleanup(func() { _ = store2.Close() })

	_, body, err := store2.GetObject(ctx, "persist", "data.bin")
	if err != nil {
		t.Fatalf("GetObject after reopen: %v", err)
	}
	if string(body) != "persisted" {
		t.Fatalf("body = %q", body)
	}
}

func TestS3Store_deleteBucket_withObject(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	if _, err := store.CreateBucket(ctx, "full"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	if _, err := store.PutObject(ctx, "full", "key.txt", []byte("x"), ""); err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	if err := store.DeleteBucket(ctx, "full"); err != ErrS3BucketNotEmpty {
		t.Fatalf("err = %v, want ErrS3BucketNotEmpty", err)
	}
}

func TestS3Store_objectVersionIDs_listAndDelete(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	if _, err := store.CreateBucket(ctx, "ver-bucket"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	unversioned, err := store.PutObject(ctx, "ver-bucket", "plain.txt", []byte("a"), "")
	if err != nil {
		t.Fatalf("PutObject unversioned: %v", err)
	}
	if unversioned.VersionID != S3NullVersionID {
		t.Fatalf("unversioned VersionID = %q", unversioned.VersionID)
	}

	if err := store.PutBucketVersioning(ctx, "ver-bucket", "Enabled"); err != nil {
		t.Fatalf("PutBucketVersioning: %v", err)
	}
	first, err := store.PutObject(ctx, "ver-bucket", "state.txt", []byte("v1"), "")
	if err != nil {
		t.Fatalf("PutObject v1: %v", err)
	}
	if first.VersionID == "" || first.VersionID == S3NullVersionID {
		t.Fatalf("enabled VersionID = %q", first.VersionID)
	}
	second, err := store.PutObject(ctx, "ver-bucket", "state.txt", []byte("v2"), "")
	if err != nil {
		t.Fatalf("PutObject v2: %v", err)
	}
	if second.VersionID == first.VersionID {
		t.Fatal("overwrite should assign a new version id")
	}

	page, err := store.ListObjectVersions(ctx, "ver-bucket", "", 0, "")
	if err != nil {
		t.Fatalf("ListObjectVersions: %v", err)
	}
	if len(page.Objects) != 2 {
		t.Fatalf("versions = %d, want 2 keys", len(page.Objects))
	}

	deleted, err := store.DeleteObjects(ctx, "ver-bucket", []S3DeleteObject{
		{Key: "state.txt", VersionID: "not-the-current-id"},
	})
	if err != nil {
		t.Fatalf("DeleteObjects mismatch: %v", err)
	}
	if len(deleted) != 1 {
		t.Fatalf("deleted = %v", deleted)
	}
	if _, err := store.HeadObject(ctx, "ver-bucket", "state.txt"); err != nil {
		t.Fatal("mismatch VersionId must not remove the current object")
	}

	if _, err := store.DeleteObjects(ctx, "ver-bucket", []S3DeleteObject{
		{Key: "state.txt", VersionID: second.VersionID},
		{Key: "plain.txt", VersionID: S3NullVersionID},
	}); err != nil {
		t.Fatalf("DeleteObjects match: %v", err)
	}
	if _, err := store.HeadObject(ctx, "ver-bucket", "state.txt"); err != ErrS3ObjectNotFound {
		t.Fatalf("state.txt still present: %v", err)
	}
}
