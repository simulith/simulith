package state

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func Test_s3EncodeDiskSegment_literalPercent(t *testing.T) {
	t.Parallel()
	seg := "a%3Ab"
	enc := s3EncodeDiskSegment(seg)
	if enc == seg || enc == "a%3Ab" {
		t.Fatalf("encoded = %q, want distinct from literal and from colon encoding", enc)
	}
	if enc != "a%253Ab" {
		t.Fatalf("encoded = %q", enc)
	}
}

func Test_s3EncodeDiskSegment_colons(t *testing.T) {
	t.Parallel()
	seg := "1798060700008-2026-12-23T21:18:20.008Z"
	if !s3DiskSegmentNeedsEscape(seg) {
		t.Fatalf("s3DiskSegmentNeedsEscape returned false for %q", seg)
	}
	enc := s3EncodeDiskSegment(seg)
	if strings.Contains(enc, ":") {
		t.Fatalf("encoded = %q", enc)
	}
	if enc == seg {
		t.Fatalf("expected encoding")
	}
}

func TestS3Store_putObject_windowsUnsafeKeySegments(t *testing.T) {
	if !s3DiskEncodeSegments() {
		t.Skip("Windows-only percent-encoded disk paths")
	}
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	if _, err := store.CreateBucket(ctx, "deploy"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}

	key := "serverless/hello-simulith/dev/1798060700008-2026-12-23T21:18:20.008Z/hello-simulith.zip"
	body := []byte("artifact-bytes")
	put, err := store.PutObject(ctx, "deploy", key, body, "application/zip")
	if err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	if put.Key != key {
		t.Fatalf("Key = %q", put.Key)
	}

	got, readBody, err := store.GetObject(ctx, "deploy", key)
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	if string(readBody) != string(body) || got.ETag != put.ETag {
		t.Fatalf("GetObject mismatch")
	}

	objectPath, err := s3ObjectPath(store.S3DataDir(), "deploy", key)
	if err != nil {
		t.Fatalf("s3ObjectPath: %v", err)
	}
	rel, err := filepath.Rel(store.S3DataDir(), objectPath)
	if err != nil {
		t.Fatalf("Rel: %v", err)
	}
	if strings.Contains(rel, ":") {
		t.Fatalf("object rel path must not contain colon: %q", rel)
	}
	encodedSegment := filepath.Base(filepath.Dir(objectPath))
	if !strings.Contains(encodedSegment, "2026-12-23T21%3A18%3A20.008Z") {
		t.Fatalf("encoded segment = %q", encodedSegment)
	}

	if err := store.DeleteObject(ctx, "deploy", key); err != nil {
		t.Fatalf("DeleteObject: %v", err)
	}
}