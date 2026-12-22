package state

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
)

func TestS3Store_listBuckets_empty(t *testing.T) {
	t.Parallel()

	store, err := OpenSQLite(config.State{
		Driver: "sqlite",
		Path:   filepath.Join(t.TempDir(), "state.db"),
	})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer store.Close()

	if err := store.EnsureS3Layout(context.Background()); err != nil {
		t.Fatalf("EnsureS3Layout: %v", err)
	}

	buckets, err := store.ListBuckets(context.Background())
	if err != nil {
		t.Fatalf("ListBuckets: %v", err)
	}
	if len(buckets) != 0 {
		t.Fatalf("expected 0 buckets, got %d", len(buckets))
	}
}

func TestS3Store_dataDir_underStateParent(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "state.db")
	store, err := OpenSQLite(config.State{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer store.Close()

	want := filepath.Join(dir, "nested", "s3")
	if got := store.S3DataDir(); got != want {
		t.Fatalf("S3DataDir = %q, want %q", got, want)
	}
}
