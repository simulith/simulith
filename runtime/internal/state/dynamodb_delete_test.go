package state_test

import (
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestDeleteTable_removesTableAndItems(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	payload := []byte(`{"description":{"TableName":"Music","TableStatus":"ACTIVE"}}`)
	if err := store.PutTable(ctx, "Music", payload); err != nil {
		t.Fatalf("PutTable: %v", err)
	}
	if err := store.PutItem(ctx, "Music", `{"Artist":{"S":"A"}}`, []byte(`{"Artist":{"S":"A"}}`)); err != nil {
		t.Fatalf("PutItem: %v", err)
	}
	if err := store.PutItem(ctx, "Music", `{"Artist":{"S":"B"}}`, []byte(`{"Artist":{"S":"B"}}`)); err != nil {
		t.Fatalf("PutItem: %v", err)
	}

	items, err := store.ListItemsForTable(ctx, "Music")
	if err != nil || len(items) != 2 {
		t.Fatalf("ListItemsForTable = %d items err=%v", len(items), err)
	}

	if err := store.DeleteTable(ctx, "Music"); err != nil {
		t.Fatalf("DeleteTable: %v", err)
	}
	if _, err := store.GetTable(ctx, "Music"); err != state.ErrTableNotFound {
		t.Fatalf("GetTable after delete = %v", err)
	}
	items, err = store.ListItemsForTable(ctx, "Music")
	if err != nil {
		t.Fatalf("ListItemsForTable: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("items after delete = %d", len(items))
	}
}

func TestDeleteTable_notFound(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if err := store.DeleteTable(t.Context(), "missing"); err != state.ErrTableNotFound {
		t.Fatalf("DeleteTable = %v", err)
	}
}
