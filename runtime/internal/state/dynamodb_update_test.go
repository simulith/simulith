package state_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestSQLiteStore_UpdateTable(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "state.db")
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutTable(ctx, "Music", []byte(`{"description":{"TableName":"Music"}}`)); err != nil {
		t.Fatalf("PutTable: %v", err)
	}
	if err := store.UpdateTable(ctx, "Music", []byte(`{"description":{"TableName":"Music","TableStatus":"ACTIVE"}}`)); err != nil {
		t.Fatalf("UpdateTable: %v", err)
	}
	raw, err := store.GetTable(ctx, "Music")
	if err != nil {
		t.Fatalf("GetTable: %v", err)
	}
	if string(raw) != `{"description":{"TableName":"Music","TableStatus":"ACTIVE"}}` {
		t.Fatalf("GetTable: got %s", raw)
	}
	if err := store.UpdateTable(ctx, "Missing", []byte(`{}`)); err != state.ErrTableNotFound {
		t.Fatalf("UpdateTable missing: got %v", err)
	}
}
