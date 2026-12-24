package state

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// seedStaleLiteralPlus4070Encoded simulates v0.406.2 literal leftovers with v0.407.0 encoded as canonical bytes.
func seedStaleLiteralPlus4070Encoded(t *testing.T, store *SQLiteStore, bucket, key string, staleLiteral, current []byte) {
	t.Helper()
	ctx := context.Background()
	dataDir := store.S3DataDir()
	if err := os.MkdirAll(filepath.Join(dataDir, bucket), 0o755); err != nil {
		t.Fatalf("mkdir bucket: %v", err)
	}
	now := time.Now().UTC()
	if _, err := store.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO s3_buckets (name, created_at) VALUES (?, ?)`,
		bucket, now.Format(time.RFC3339Nano),
	); err != nil {
		t.Fatalf("insert bucket: %v", err)
	}
	leg, err := s3ObjectPathLegacy(dataDir, bucket, key)
	if err != nil {
		t.Fatalf("legacy path: %v", err)
	}
	if err := s3MkdirAllForObjectParent(filepath.Dir(leg)); err != nil {
		t.Fatalf("mkdir legacy parent: %v", err)
	}
	if err := os.WriteFile(leg, staleLiteral, 0o644); err != nil {
		t.Fatalf("write stale literal: %v", err)
	}
	enc, err := s3ObjectPathEncoded(dataDir, bucket, key)
	if err != nil {
		t.Fatalf("encoded path: %v", err)
	}
	if err := s3MkdirAllForObjectParent(filepath.Dir(enc)); err != nil {
		t.Fatalf("mkdir encoded parent: %v", err)
	}
	if err := os.WriteFile(enc, current, 0o644); err != nil {
		t.Fatalf("write encoded current: %v", err)
	}
	sum := md5.Sum(current)
	etag := hex.EncodeToString(sum[:])
	if _, err := store.upsertObjectMetadata(ctx, bucket, key, "application/octet-stream", etag, int64(len(current)), now); err != nil {
		t.Fatalf("upsert metadata: %v", err)
	}
}

func TestS3Store_round7_staleLiteral_putPercentKey_doesNotCorruptColon(t *testing.T) {
	if s3DiskEncodeSegments() {
		t.Skip("Linux/Docker canonical encoded paths")
	}
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	current := []byte("v2-CURRENT-data")
	seedStaleLiteralPlus4070Encoded(t, store, "stale-one", "a:b", []byte("v1-old-content"), current)
	if _, err := store.PutObject(ctx, "stale-one", "a%3Ab", []byte("another-object!"), "text/plain"); !errors.Is(err, ErrS3DiskPathCollision) {
		t.Fatalf("PutObject a%%3Ab = %v, want Conflict", err)
	}
	_, body, err := store.GetObject(ctx, "stale-one", "a:b")
	if err != nil || string(body) != string(current) {
		t.Fatalf("a:b after blocked put: %v body=%q", err, body)
	}
}

func TestS3Store_round7_staleLiteral_deletePercentKey_preservesColon(t *testing.T) {
	if s3DiskEncodeSegments() {
		t.Skip("Linux/Docker canonical encoded paths")
	}
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	body := []byte("identical")
	seedStaleLiteralPlus4070Encoded(t, store, "stale-two", "a:b", []byte("stale"), body)
	sum := md5.Sum(body)
	etag := hex.EncodeToString(sum[:])
	now := time.Now().UTC()
	if _, err := store.upsertObjectMetadata(ctx, "stale-two", "a%3Ab", "application/octet-stream", etag, int64(len(body)), now); err != nil {
		t.Fatalf("upsert a%%3Ab metadata: %v", err)
	}
	if err := store.DeleteObject(ctx, "stale-two", "a%3Ab"); err != nil {
		t.Fatalf("DeleteObject a%%3Ab: %v", err)
	}
	_, got, err := store.GetObject(ctx, "stale-two", "a:b")
	if err != nil || string(got) != string(body) {
		t.Fatalf("a:b after delete a%%3Ab: %v body=%q", err, got)
	}
}

func TestS3Store_round7_staleLiteral_putPercentDir_doesNotCorruptColon(t *testing.T) {
	if s3DiskEncodeSegments() {
		t.Skip("Linux/Docker canonical encoded paths")
	}
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	current := []byte("v2-CURRENT-d1")
	seedLegacyS3Object(t, store, "stale-three", "d:1/f", []byte("child-object"))
	seedStaleLiteralPlus4070Encoded(t, store, "stale-three", "d:1", []byte("stale-d1"), current)
	if _, err := store.PutObject(ctx, "stale-three", "d%3A1", []byte("another-object"), "text/plain"); !errors.Is(err, ErrS3DiskPathCollision) {
		t.Fatalf("PutObject d%%3A1 = %v, want Conflict", err)
	}
	_, body, err := store.GetObject(ctx, "stale-three", "d:1")
	if err != nil || string(body) != string(current) {
		t.Fatalf("d:1: %v body=%q", err, body)
	}
}