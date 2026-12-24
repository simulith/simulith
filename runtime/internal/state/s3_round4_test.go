package state

import (
	"context"
	"errors"
	"testing"
)

func TestS3Store_crossKey_putAlternateDoesNotDeleteColon(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	if _, err := store.CreateBucket(ctx, "cross"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	if _, err := store.PutObject(ctx, "cross", "a:b", []byte("data-of-colon-key"), "text/plain"); err != nil {
		t.Fatalf("PutObject a:b: %v", err)
	}
	if _, err := store.PutObject(ctx, "cross", "a%3Ab", []byte("data-of-percent-key"), "text/plain"); err != nil {
		t.Fatalf("PutObject a%%3Ab: %v", err)
	}
	_, body, err := store.GetObject(ctx, "cross", "a:b")
	if err != nil || string(body) != "data-of-colon-key" {
		t.Fatalf("a:b after percent put: %v body=%q", err, body)
	}
}

func TestS3Store_crossKey_sameContentOverwriteDoesNotDeletePair(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	if _, err := store.CreateBucket(ctx, "cross2"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	if _, err := store.PutObject(ctx, "cross2", "x:y", []byte("same"), "text/plain"); err != nil {
		t.Fatalf("PutObject x:y: %v", err)
	}
	if _, err := store.PutObject(ctx, "cross2", "x%3Ay", []byte("same"), "text/plain"); err != nil {
		t.Fatalf("PutObject x%%3Ay: %v", err)
	}
	if _, err := store.PutObject(ctx, "cross2", "x:y", []byte("changed"), "text/plain"); err != nil {
		t.Fatalf("overwrite x:y: %v", err)
	}
	_, body, err := store.GetObject(ctx, "cross2", "x%3Ay")
	if err != nil || string(body) != "same" {
		t.Fatalf("x%%3Ay after x:y overwrite: %v body=%q", err, body)
	}
}

func TestS3Store_crossKey_multipartSameSize_noCrossDelete(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	if _, err := store.CreateBucket(ctx, "cross2"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	seedMultipart := func(key string, body []byte) {
		t.Helper()
		upload, err := store.CreateMultipartUpload(ctx, "cross2", key, "application/octet-stream")
		if err != nil {
			t.Fatalf("CreateMultipartUpload %s: %v", key, err)
		}
		etag, err := store.UploadPart(ctx, upload.UploadID, 1, body)
		if err != nil {
			t.Fatalf("UploadPart %s: %v", key, err)
		}
		if _, err := store.CompleteMultipartUpload(ctx, upload.UploadID, []S3CompletedPart{{PartNumber: 1, ETag: etag}}); err != nil {
			t.Fatalf("Complete %s: %v", key, err)
		}
	}
	seedMultipart("m:n", []byte("11111111"))
	seedMultipart("m%3An", []byte("22222222"))
	seedMultipart("m:n", []byte("33333333"))

	_, body, err := store.GetObject(ctx, "cross2", "m%3An")
	if err != nil || string(body) != "22222222" {
		t.Fatalf("m%%3An after m:n re-upload: %v body=%q", err, body)
	}
}

func TestS3Store_putObject_metadataHookFailurePreservesPrior(t *testing.T) {
	ctx := context.Background()
	store := openS3TestStore(t)
	if _, err := store.CreateBucket(ctx, "meta"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	if _, err := store.PutObject(ctx, "meta", "obj.txt", []byte("before"), "text/plain"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	prior, _ := store.HeadObject(ctx, "meta", "obj.txt")

	s3TestHookBeforeObjectMetadata = func() error {
		return errors.New("simulated metadata failure")
	}
	t.Cleanup(func() { s3TestHookBeforeObjectMetadata = nil })

	_, err := store.PutObject(ctx, "meta", "obj.txt", []byte("after"), "text/plain")
	if err == nil {
		t.Fatal("expected PutObject error from hook")
	}
	got, _ := store.HeadObject(ctx, "meta", "obj.txt")
	if got.ETag != prior.ETag || got.Size != prior.Size {
		t.Fatalf("metadata changed: before %v after %v", prior, got)
	}
	_, body, err := store.GetObject(ctx, "meta", "obj.txt")
	if err != nil || string(body) != "before" {
		t.Fatalf("GetObject: %v body=%q", err, body)
	}
}