package state

import (
	"context"
	"testing"
)

func TestS3Store_encodedDiskPaths_colonVsPercentCollision(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	const bucket = "collision"
	if _, err := store.CreateBucket(ctx, bucket); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}

	keyColon := "keys/a:b"
	keyLiteral := "keys/a%3Ab"
	if _, err := store.PutObject(ctx, bucket, keyColon, []byte("colon"), "text/plain"); err != nil {
		t.Fatalf("PutObject colon: %v", err)
	}
	if _, err := store.PutObject(ctx, bucket, keyLiteral, []byte("literal"), "text/plain"); err != nil {
		t.Fatalf("PutObject literal: %v", err)
	}

	_, bodyColon, err := store.GetObject(ctx, bucket, keyColon)
	if err != nil {
		t.Fatalf("GetObject colon: %v", err)
	}
	if string(bodyColon) != "colon" {
		t.Fatalf("colon body = %q", bodyColon)
	}

	_, bodyLiteral, err := store.GetObject(ctx, bucket, keyLiteral)
	if err != nil {
		t.Fatalf("GetObject literal: %v", err)
	}
	if string(bodyLiteral) != "literal" {
		t.Fatalf("literal body = %q", bodyLiteral)
	}

	if err := store.DeleteObject(ctx, bucket, keyLiteral); err != nil {
		t.Fatalf("DeleteObject literal: %v", err)
	}
	_, _, err = store.GetObject(ctx, bucket, keyLiteral)
	if err != ErrS3ObjectNotFound {
		t.Fatalf("literal after delete = %v", err)
	}
	_, bodyColon2, err := store.GetObject(ctx, bucket, keyColon)
	if err != nil {
		t.Fatalf("colon after literal delete: %v", err)
	}
	if string(bodyColon2) != "colon" {
		t.Fatalf("colon overwritten after literal delete, body = %q", bodyColon2)
	}
}

func TestS3Store_copyObject_colonKey(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	if _, err := store.CreateBucket(ctx, "copy-colon"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	srcKey := "deploy/2026-12-23T21:00:00.000Z/package.zip"
	if _, err := store.PutObject(ctx, "copy-colon", srcKey, []byte("zip-bytes"), "application/zip"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	if _, err := store.CopyObject(ctx, "copy-colon", "copy/target.zip", "copy-colon", srcKey); err != nil {
		t.Fatalf("CopyObject: %v", err)
	}
	_, body, err := store.GetObject(ctx, "copy-colon", "copy/target.zip")
	if err != nil {
		t.Fatalf("GetObject dest: %v", err)
	}
	if string(body) != "zip-bytes" {
		t.Fatalf("body = %q", body)
	}
}

func TestS3Store_multipartUpload_colonKey(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	if _, err := store.CreateBucket(ctx, "mp-colon"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	key := "mp/2026-12-23T21:00:00.000Z/big.bin"
	upload, err := store.CreateMultipartUpload(ctx, "mp-colon", key, "application/octet-stream")
	if err != nil {
		t.Fatalf("CreateMultipartUpload: %v", err)
	}
	etag, err := store.UploadPart(ctx, upload.UploadID, 1, []byte("part-one"))
	if err != nil {
		t.Fatalf("UploadPart: %v", err)
	}
	obj, err := store.CompleteMultipartUpload(ctx, upload.UploadID, []S3CompletedPart{
		{PartNumber: 1, ETag: etag},
	})
	if err != nil {
		t.Fatalf("CompleteMultipartUpload: %v", err)
	}
	_, body, err := store.GetObject(ctx, "mp-colon", key)
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	if string(body) != "part-one" || obj.Key != key {
		t.Fatalf("got key=%q body=%q", obj.Key, body)
	}
}