package state

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestS3Store_round5_upgrade4070_putPercentKey_preservesColon(t *testing.T) {
	if s3DiskEncodeSegments() {
		t.Skip("Linux/Docker migration scenario")
	}
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	seedV04070EncodedObject(t, store, "cross", "a:b", []byte("data-of-colon-key"))
	if err := store.EnsureS3Layout(ctx); err != nil {
		t.Fatalf("EnsureS3Layout: %v", err)
	}
	if _, err := store.PutObject(ctx, "cross", "a%3Ab", []byte("data-of-percent-key"), "text/plain"); err != nil {
		t.Fatalf("PutObject a%%3Ab: %v", err)
	}
	_, body, err := store.GetObject(ctx, "cross", "a:b")
	if err != nil || string(body) != "data-of-colon-key" {
		t.Fatalf("a:b: %v body=%q", err, body)
	}
}

func TestS3Store_round5_deleteColon_leavesPercentKey(t *testing.T) {
	if s3DiskEncodeSegments() {
		t.Skip("Linux/Docker delete scenario")
	}
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	if _, err := store.CreateBucket(ctx, "delb"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	if _, err := store.PutObject(ctx, "delb", "x:y", []byte("same"), "text/plain"); err != nil {
		t.Fatalf("PutObject x:y: %v", err)
	}
	if _, err := store.PutObject(ctx, "delb", "x%3Ay", []byte("same"), "text/plain"); err != nil {
		t.Fatalf("PutObject x%%3Ay: %v", err)
	}
	if err := store.DeleteObject(ctx, "delb", "x:y"); err != nil {
		t.Fatalf("DeleteObject: %v", err)
	}
	_, body, err := store.GetObject(ctx, "delb", "x%3Ay")
	if err != nil || string(body) != "same" {
		t.Fatalf("x%%3Ay after delete x:y: %v body=%q", err, body)
	}
}

func TestS3Store_round5_linuxLiteralMigration_renamesEncoded(t *testing.T) {
	if s3DiskEncodeSegments() {
		t.Skip("Linux/Docker only")
	}
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	key := "iso/2026-12-23T01:02:03.004Z/f"
	seedV04070EncodedObject(t, store, "mig", key, []byte("payload"))
	enc, _ := s3ObjectPathEncoded(store.S3DataDir(), "mig", key)
	leg, _ := s3ObjectPathLegacy(store.S3DataDir(), "mig", key)
	if err := store.EnsureS3Layout(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := os.Stat(enc); !os.IsNotExist(err) {
		t.Fatalf("encoded should be renamed away")
	}
	if _, err := os.Stat(leg); err != nil {
		t.Fatalf("literal missing: %v", err)
	}
	_, body, err := store.GetObject(ctx, "mig", key)
	if err != nil || string(body) != "payload" {
		t.Fatalf("GetObject: %v %q", err, body)
	}
}

func Test_s3ReadFileRange_rejectsShortRead(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "obj")
	if err := os.WriteFile(path, []byte("abcdef"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := s3ReadFileRange(path, 6, 0, 3)
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if err := os.WriteFile(path, []byte("ab"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s3ReadFileRange(path, 6, 0, 3); err != ErrS3RangeReadInconsistent {
		t.Fatalf("err = %v", err)
	}
}