//go:build windows

package state

import (
	"os"
	"path/filepath"
	"testing"
)

// TestS3Store_putObject_fileLockedDuringReplace documents lock.py: PUT should fail or succeed
// without leaving HEAD/GET inconsistent when the destination file is open for read.
func TestS3Store_putObject_fileLockedDuringReplace(t *testing.T) {
	ctx := t.Context()
	store := openS3TestStore(t)
	if _, err := store.CreateBucket(ctx, "lockbkt"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	const key = "grow"
	if _, err := store.PutObject(ctx, "lockbkt", key, []byte("old-content"), "text/plain"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	objectPath, err := s3ObjectPathWrite(store.S3DataDir(), "lockbkt", key)
	if err != nil {
		t.Fatalf("path: %v", err)
	}
	f, err := os.OpenFile(objectPath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("open for read lock simulation: %v", err)
	}
	defer f.Close()

	_, putErr := store.PutObject(ctx, "lockbkt", key, []byte("new-content-which-is-longer"), "text/plain")
	prior, _ := store.HeadObject(ctx, "lockbkt", key)
	_, body, getErr := store.GetObject(ctx, "lockbkt", key)

	if putErr != nil {
		if prior.Size != int64(len("old-content")) {
			t.Fatalf("HEAD size changed on failed PUT: %d", prior.Size)
		}
		if getErr != nil || string(body) != "old-content" {
			t.Fatalf("GET after failed PUT: err=%v body=%q", getErr, body)
		}
		return
	}
	if getErr != nil {
		t.Fatalf("GET: %v", getErr)
	}
	if string(body) != "new-content-which-is-longer" {
		t.Fatalf("body = %q", body)
	}
	if filepath.Base(objectPath) != key {
		t.Fatalf("unexpected path layout")
	}
}