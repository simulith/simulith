package state

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

func TestS3Store_multipartUpload_roundTrip(t *testing.T) {
	store := openS3TestStore(t)
	ctx := context.Background()

	if _, err := store.CreateBucket(ctx, "mp-bucket"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}

	upload, err := store.CreateMultipartUpload(ctx, "mp-bucket", "big/file.bin", "application/octet-stream")
	if err != nil {
		t.Fatalf("CreateMultipartUpload: %v", err)
	}
	if upload.UploadID == "" {
		t.Fatal("expected upload id")
	}

	etag1, err := store.UploadPart(ctx, upload.UploadID, 1, []byte("hello "))
	if err != nil {
		t.Fatalf("UploadPart 1: %v", err)
	}
	etag2, err := store.UploadPart(ctx, upload.UploadID, 2, []byte("world"))
	if err != nil {
		t.Fatalf("UploadPart 2: %v", err)
	}

	obj, err := store.CompleteMultipartUpload(ctx, upload.UploadID, []S3CompletedPart{
		{PartNumber: 1, ETag: etag1},
		{PartNumber: 2, ETag: `"` + etag2 + `"`},
	})
	if err != nil {
		t.Fatalf("CompleteMultipartUpload: %v", err)
	}
	if obj.Size != 11 {
		t.Fatalf("size = %d, want 11", obj.Size)
	}
	if !bytes.Contains([]byte(obj.ETag), []byte("-2")) {
		t.Fatalf("multipart etag = %q", obj.ETag)
	}

	got, body, err := store.GetObject(ctx, "mp-bucket", "big/file.bin")
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	if string(body) != "hello world" {
		t.Fatalf("body = %q", body)
	}
	if got.ETag != obj.ETag {
		t.Fatalf("etag mismatch: got %q obj %q", got.ETag, obj.ETag)
	}
}

func TestS3Store_multipartUpload_abort(t *testing.T) {
	store := openS3TestStore(t)
	ctx := context.Background()

	if _, err := store.CreateBucket(ctx, "abort-bucket"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	upload, err := store.CreateMultipartUpload(ctx, "abort-bucket", "x.txt", "text/plain")
	if err != nil {
		t.Fatalf("CreateMultipartUpload: %v", err)
	}
	if _, err := store.UploadPart(ctx, upload.UploadID, 1, []byte("x")); err != nil {
		t.Fatalf("UploadPart: %v", err)
	}
	if err := store.AbortMultipartUpload(ctx, upload.UploadID); err != nil {
		t.Fatalf("AbortMultipartUpload: %v", err)
	}
	if err := store.AbortMultipartUpload(ctx, upload.UploadID); !errors.Is(err, ErrS3UploadNotFound) {
		t.Fatalf("second abort = %v, want ErrS3UploadNotFound", err)
	}
}

func TestS3Store_multipartUpload_invalidPartETag(t *testing.T) {
	store := openS3TestStore(t)
	ctx := context.Background()

	if _, err := store.CreateBucket(ctx, "bad-bucket"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	upload, err := store.CreateMultipartUpload(ctx, "bad-bucket", "k", "")
	if err != nil {
		t.Fatalf("CreateMultipartUpload: %v", err)
	}
	if _, err := store.UploadPart(ctx, upload.UploadID, 1, []byte("a")); err != nil {
		t.Fatalf("UploadPart: %v", err)
	}
	_, err = store.CompleteMultipartUpload(ctx, upload.UploadID, []S3CompletedPart{
		{PartNumber: 1, ETag: "deadbeef"},
	})
	if !errors.Is(err, ErrS3InvalidPart) {
		t.Fatalf("CompleteMultipartUpload = %v, want ErrS3InvalidPart", err)
	}
}
