//go:build !windows

package state

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestS3Store_round6_migration_chainPrefix_doesNotFatal(t *testing.T) {
	if s3DiskEncodeSegments() {
		t.Skip("Linux/Docker only")
	}
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	seedLegacyS3Object(t, store, "chain", "t:x", []byte("data|t:x"))
	seedV04070EncodedObject(t, store, "chain", "t:x/y", []byte("data|t:x/y"))
	if err := store.EnsureS3Layout(ctx); err != nil {
		t.Fatalf("EnsureS3Layout: %v", err)
	}
	for _, key := range []string{"t:x", "t:x/y"} {
		_, body, err := store.GetObject(ctx, "chain", key)
		if err != nil || string(body) != "data|"+key {
			t.Fatalf("GetObject %q: %v %q", key, err, body)
		}
	}
}

func TestS3Store_round6_migration_clash_doesNotFatal(t *testing.T) {
	if s3DiskEncodeSegments() {
		t.Skip("Linux/Docker only")
	}
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	seedLegacyS3Object(t, store, "clash", "d:1", []byte("data|d:1"))
	seedV04070EncodedObject(t, store, "clash", "d%3A1/f", []byte("data|d%3A1/f"))
	if err := store.EnsureS3Layout(ctx); err != nil {
		t.Fatalf("EnsureS3Layout: %v", err)
	}
	for _, key := range []string{"d:1", "d%3A1/f"} {
		_, body, err := store.GetObject(ctx, "clash", key)
		if err != nil || string(body) != "data|"+key {
			t.Fatalf("GetObject %q: %v %q", key, err, body)
		}
	}
}

func TestS3Store_round6_migration_prunesEmptyEncodedDirs(t *testing.T) {
	if s3DiskEncodeSegments() {
		t.Skip("Linux/Docker only")
	}
	t.Parallel()
	ctx := context.Background()
	store := openS3TestStore(t)
	key := "iso/2026-12-23T01:02:03.004Z/f"
	seedV04070EncodedObject(t, store, "prune", key, []byte("x"))
	enc, _ := s3ObjectPathEncoded(store.S3DataDir(), "prune", key)
	if err := store.EnsureS3Layout(ctx); err != nil {
		t.Fatalf("EnsureS3Layout: %v", err)
	}
	encParent := filepath.Dir(enc)
	if _, err := os.Stat(encParent); !os.IsNotExist(err) {
		t.Fatalf("expected encoded parent dir pruned, err=%v", err)
	}
}