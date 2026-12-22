package state

import (
	"context"
	"strings"
	"testing"
)

func TestS3Store_copyObject_sameBucket(t *testing.T) {
	ctx := context.Background()
	store := openS3TestStore(t)

	if _, err := store.CreateBucket(ctx, "copy-bucket"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	if _, err := store.PutObject(ctx, "copy-bucket", "src.txt", []byte("copy me"), "text/plain"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}

	copied, err := store.CopyObject(ctx, "copy-bucket", "dst.txt", "copy-bucket", "src.txt")
	if err != nil {
		t.Fatalf("CopyObject: %v", err)
	}
	if copied.Key != "dst.txt" {
		t.Fatalf("copied key = %q", copied.Key)
	}

	_, body, err := store.GetObject(ctx, "copy-bucket", "dst.txt")
	if err != nil {
		t.Fatalf("GetObject dst: %v", err)
	}
	if string(body) != "copy me" {
		t.Fatalf("dst body = %q", body)
	}
}

func TestS3Store_copyObject_crossBucket(t *testing.T) {
	ctx := context.Background()
	store := openS3TestStore(t)

	for _, b := range []string{"src-bucket", "dst-bucket"} {
		if _, err := store.CreateBucket(ctx, b); err != nil {
			t.Fatalf("CreateBucket %s: %v", b, err)
		}
	}
	if _, err := store.PutObject(ctx, "src-bucket", "data.json", []byte(`{"a":1}`), "application/json"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}

	if _, err := store.CopyObject(ctx, "dst-bucket", "import/data.json", "src-bucket", "data.json"); err != nil {
		t.Fatalf("CopyObject: %v", err)
	}

	obj, body, err := store.GetObject(ctx, "dst-bucket", "import/data.json")
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	if obj.ContentType != "application/json" {
		t.Fatalf("content type = %q", obj.ContentType)
	}
	if string(body) != `{"a":1}` {
		t.Fatalf("body = %q", body)
	}
}

func TestS3Store_copyObject_noSuchKey(t *testing.T) {
	ctx := context.Background()
	store := openS3TestStore(t)

	if _, err := store.CreateBucket(ctx, "copy-bucket"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	_, err := store.CopyObject(ctx, "copy-bucket", "dst.txt", "copy-bucket", "missing.txt")
	if err != ErrS3ObjectNotFound {
		t.Fatalf("err = %v, want ErrS3ObjectNotFound", err)
	}
}

func TestS3Store_deleteObjects_batch(t *testing.T) {
	ctx := context.Background()
	store := openS3TestStore(t)

	if _, err := store.CreateBucket(ctx, "batch-bucket"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	for _, key := range []string{"a.txt", "b.txt", "c.txt"} {
		if _, err := store.PutObject(ctx, "batch-bucket", key, []byte("x"), ""); err != nil {
			t.Fatalf("PutObject %s: %v", key, err)
		}
	}

	deleted, err := store.DeleteObjects(ctx, "batch-bucket", []S3DeleteObject{
		{Key: "a.txt"}, {Key: "b.txt"},
	})
	if err != nil {
		t.Fatalf("DeleteObjects: %v", err)
	}
	if len(deleted) != 2 {
		t.Fatalf("deleted = %v", deleted)
	}

	_, err = store.HeadObject(ctx, "batch-bucket", "c.txt")
	if err != nil {
		t.Fatalf("c.txt should exist: %v", err)
	}
	for _, key := range []string{"a.txt", "b.txt"} {
		if _, err := store.HeadObject(ctx, "batch-bucket", key); err != ErrS3ObjectNotFound {
			t.Fatalf("HeadObject %s: err = %v, want not found", key, err)
		}
	}
}

func TestS3Store_deleteObjects_idempotentMissing(t *testing.T) {
	ctx := context.Background()
	store := openS3TestStore(t)

	if _, err := store.CreateBucket(ctx, "batch-bucket"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	deleted, err := store.DeleteObjects(ctx, "batch-bucket", []S3DeleteObject{{Key: "gone.txt"}})
	if err != nil {
		t.Fatalf("DeleteObjects: %v", err)
	}
	if len(deleted) != 1 || deleted[0].Key != "gone.txt" {
		t.Fatalf("deleted = %v", deleted)
	}
}

func TestS3Store_deleteObjects_tooManyKeys(t *testing.T) {
	ctx := context.Background()
	store := openS3TestStore(t)

	if _, err := store.CreateBucket(ctx, "batch-bucket"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	keys := make([]S3DeleteObject, maxDeleteObjectsKeys+1)
	for i := range keys {
		keys[i] = S3DeleteObject{Key: "k.txt"}
	}
	_, err := store.DeleteObjects(ctx, "batch-bucket", keys)
	if err == nil || !strings.Contains(err.Error(), "too many keys") {
		t.Fatalf("err = %v, want too many keys", err)
	}
}
