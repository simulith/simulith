package state

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// seedV04070EncodedObject simulates v0.407.0 on-disk files (encoded segments on every OS).
func seedV04070EncodedObject(t *testing.T, store *SQLiteStore, bucket, key string, body []byte) {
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
	encPath, err := s3ObjectPathEncoded(store.S3DataDir(), bucket, key)
	if err != nil {
		t.Fatalf("encoded path: %v", err)
	}
	if err := s3MkdirAllForObjectParent(filepath.Dir(encPath)); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(encPath, body, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	sum := md5.Sum(body)
	etag := hex.EncodeToString(sum[:])
	if _, err := store.upsertObjectMetadata(ctx, bucket, key, "application/octet-stream", etag, int64(len(body)), now); err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestS3Store_upgrade_v04070_encodedColonKey_getObject(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	key := "deploy/2026-12-23T21:18:20.008Z/package.zip"
	body := []byte("encoded-4070-bytes")
	seedV04070EncodedObject(t, store, "enc4070", key, body)

	_, read, err := store.GetObject(ctx, "enc4070", key)
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	if string(read) != string(body) {
		t.Fatalf("body = %q", read)
	}
}

func TestS3Store_upgrade_mixed4062LiteralAnd4070Encoded(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	if _, err := store.CreateBucket(ctx, "mixup"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	seedLegacyS3Object(t, store, "mixup", "literal/only.txt", []byte("legacy"))
	seedV04070EncodedObject(t, store, "mixup", "iso/2026-12-23T01:02:03.004Z/bin", []byte("encoded"))

	_, a, err := store.GetObject(ctx, "mixup", "literal/only.txt")
	if err != nil || string(a) != "legacy" {
		t.Fatalf("literal: %v %q", err, a)
	}
	_, b, err := store.GetObject(ctx, "mixup", "iso/2026-12-23T01:02:03.004Z/bin")
	if err != nil || string(b) != "encoded" {
		t.Fatalf("encoded: %v %q", err, b)
	}
}

func TestS3Store_reupload_replacesStale4070Encoded_file(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	key := "reup/2026-12-23T21:00:00.000Z/data.bin"
	seedV04070EncodedObject(t, store, "reup", key, []byte("stale-content-from-4070"))

	time.Sleep(10 * time.Millisecond)
	if _, err := store.PutObject(ctx, "reup", key, []byte("fresh-after-4071"), "application/octet-stream"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	_, read, err := store.GetObject(ctx, "reup", key)
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	if string(read) != "fresh-after-4071" {
		t.Fatalf("body = %q", read)
	}
	writePath, _ := s3ObjectPathWrite(store.S3DataDir(), "reup", key)
	encPath, _ := s3ObjectPathEncoded(store.S3DataDir(), "reup", key)
	if writePath != encPath {
		if _, err := os.Stat(encPath); !os.IsNotExist(err) {
			t.Fatalf("expected stale v0.407.0 encoded path removed, stat err=%v", err)
		}
	}
}

func TestS3Store_putObject_concurrentGet_noMissingKey(t *testing.T) {
	if s3DiskEncodeSegments() {
		t.Skip("atomic overwrite rename differs on Windows; covered on Linux CI")
	}
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	const bucket = "race"
	key := "obj/race.txt"
	if _, err := store.CreateBucket(ctx, bucket); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	if _, err := store.PutObject(ctx, bucket, key, []byte("seed"), "text/plain"); err != nil {
		t.Fatalf("seed PutObject: %v", err)
	}

	var missing atomic.Int32
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				_, _, err := store.GetObject(ctx, bucket, key)
				if errors.Is(err, ErrS3ObjectNotFound) {
					missing.Add(1)
				}
			}
		}
	}()

	for i := 0; i < 50; i++ {
		body := []byte{byte(i)}
		if _, err := store.PutObject(ctx, bucket, key, body, "text/plain"); err != nil {
			close(stop)
			wg.Wait()
			t.Fatalf("PutObject %d: %v", i, err)
		}
	}
	close(stop)
	wg.Wait()
	if n := missing.Load(); n > 0 {
		t.Fatalf("GetObject returned NoSuchKey %d times during overwrite", n)
	}
}