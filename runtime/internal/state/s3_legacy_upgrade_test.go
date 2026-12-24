package state

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// seedLegacyS3Object simulates simulith v0.406.2 on-disk layout (literal key paths).
func seedLegacyS3Object(t *testing.T, store *SQLiteStore, bucket, key string, body []byte) {
	t.Helper()
	ctx := context.Background()
	if _, err := store.CreateBucket(ctx, bucket); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	legacyPath, err := s3ObjectPathLegacy(store.S3DataDir(), bucket, key)
	if err != nil {
		t.Fatalf("legacy path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(legacyPath, body, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	sum := md5.Sum(body)
	etag := hex.EncodeToString(sum[:])
	now := time.Now().UTC()
	if _, err := store.upsertObjectMetadata(ctx, bucket, key, "text/plain", etag, int64(len(body)), now); err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestS3Store_upgrade_legacyPercentKey_readableDeletable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	key := "legacy/pct%25file.txt"
	body := []byte("percent-body")
	seedLegacyS3Object(t, store, "upg", key, body)

	got, read, err := store.GetObject(ctx, "upg", key)
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	if string(read) != string(body) || got.ETag == "" {
		t.Fatalf("mismatch")
	}
	if err := store.DeleteObject(ctx, "upg", key); err != nil {
		t.Fatalf("DeleteObject: %v", err)
	}
	if err := store.DeleteBucket(ctx, "upg"); err != nil {
		t.Fatalf("DeleteBucket: %v", err)
	}
}

func TestS3Store_upgrade_mixedLegacyAndEncoded(t *testing.T) {
	if !s3DiskEncodeSegments() {
		t.Skip("Windows-only encoded disk paths")
	}
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	if _, err := store.CreateBucket(ctx, "mix"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	if _, err := store.PutObject(ctx, "mix", "keys/a:b", []byte("colon"), "text/plain"); err != nil {
		t.Fatalf("PutObject colon: %v", err)
	}
	if _, err := store.PutObject(ctx, "mix", "keys/a%3Ab", []byte("literal"), "text/plain"); err != nil {
		t.Fatalf("PutObject literal: %v", err)
	}
	_, lit, err := store.GetObject(ctx, "mix", "keys/a%3Ab")
	if err != nil || string(lit) != "literal" {
		t.Fatalf("literal: %v body=%q", err, lit)
	}
	_, col, err := store.GetObject(ctx, "mix", "keys/a:b")
	if err != nil || string(col) != "colon" {
		t.Fatalf("colon: %v body=%q", err, col)
	}
	if err := store.DeleteObject(ctx, "mix", "keys/a%3Ab"); err != nil {
		t.Fatalf("delete literal: %v", err)
	}
	_, col2, err := store.GetObject(ctx, "mix", "keys/a:b")
	if err != nil || string(col2) != "colon" {
		t.Fatalf("colon after literal delete: %v", err)
	}
}