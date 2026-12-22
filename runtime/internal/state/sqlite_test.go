package state_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestSQLiteStore_putGetRoundTrip(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "state.db")
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	payload := []byte(`{"description":{"TableName":"Music"}}`)
	if err := store.PutTable(ctx, "Music", payload); err != nil {
		t.Fatalf("PutTable: %v", err)
	}

	got, err := store.GetTable(ctx, "Music")
	if err != nil {
		t.Fatalf("GetTable: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("got %s", got)
	}
}

func TestSQLiteStore_duplicateTable(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutTable(ctx, "t1", []byte(`{}`)); err != nil {
		t.Fatalf("PutTable: %v", err)
	}
	if err := store.PutTable(ctx, "t1", []byte(`{}`)); err != state.ErrTableExists {
		t.Fatalf("expected ErrTableExists, got %v", err)
	}
}

func TestSQLiteStore_itemPutGetOverwrite(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	key := `{"Artist":{"S":"A"}}`
	item1 := []byte(`{"Artist":{"S":"A"},"Title":{"S":"One"}}`)
	item2 := []byte(`{"Artist":{"S":"A"},"Title":{"S":"Two"}}`)

	if err := store.PutItem(ctx, "Music", key, item1); err != nil {
		t.Fatalf("PutItem: %v", err)
	}
	got, err := store.GetItem(ctx, "Music", key)
	if err != nil {
		t.Fatalf("GetItem: %v", err)
	}
	if string(got) != string(item1) {
		t.Fatalf("got %s", got)
	}

	if err := store.PutItem(ctx, "Music", key, item2); err != nil {
		t.Fatalf("PutItem overwrite: %v", err)
	}
	got, err = store.GetItem(ctx, "Music", key)
	if err != nil {
		t.Fatalf("GetItem after overwrite: %v", err)
	}
	if string(got) != string(item2) {
		t.Fatalf("got %s", got)
	}
}

func TestSQLiteStore_itemNotFound(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	_, err = store.GetItem(context.Background(), "Music", `{"Artist":{"S":"missing"}}`)
	if err != state.ErrItemNotFound {
		t.Fatalf("expected ErrItemNotFound, got %v", err)
	}
}

func TestSQLiteStore_itemPersistenceAcrossReopen(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "state.db")
	ctx := context.Background()
	key := `{"Id":{"S":"1"}}`
	payload := []byte(`{"Id":{"S":"1"},"Name":{"S":"demo"}}`)

	store1, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	if err := store1.PutItem(ctx, "T", key, payload); err != nil {
		t.Fatalf("PutItem: %v", err)
	}
	if err := store1.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	store2, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { _ = store2.Close() })

	got, err := store2.GetItem(ctx, "T", key)
	if err != nil {
		t.Fatalf("GetItem: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("got %s", got)
	}
}

func TestSQLiteStore_persistenceAcrossReopen(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "state.db")
	ctx := context.Background()
	payload := []byte(`{"description":{"TableName":"Persist"}}`)

	store1, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	if err := store1.PutTable(ctx, "Persist", payload); err != nil {
		t.Fatalf("PutTable: %v", err)
	}
	if err := store1.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	store2, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { _ = store2.Close() })

	got, err := store2.GetTable(ctx, "Persist")
	if err != nil {
		t.Fatalf("GetTable: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("got %s", got)
	}
}

func TestSQLiteStore_listItemsForTable(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	key1 := `{"Artist":{"S":"A"}}`
	key2 := `{"Artist":{"S":"B"}}`
	if err := store.PutItem(ctx, "Music", key1, []byte(`{"Artist":{"S":"A"},"Title":{"S":"One"}}`)); err != nil {
		t.Fatalf("PutItem 1: %v", err)
	}
	if err := store.PutItem(ctx, "Music", key2, []byte(`{"Artist":{"S":"B"},"Title":{"S":"Two"}}`)); err != nil {
		t.Fatalf("PutItem 2: %v", err)
	}
	if err := store.PutItem(ctx, "Other", key1, []byte(`{"Artist":{"S":"A"}}`)); err != nil {
		t.Fatalf("PutItem other table: %v", err)
	}

	items, err := store.ListItemsForTable(ctx, "Music")
	if err != nil {
		t.Fatalf("ListItemsForTable: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
}

func TestSQLiteStore_deleteItem(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	key := `{"Artist":{"S":"A"}}`
	if err := store.PutItem(ctx, "Music", key, []byte(`{"Artist":{"S":"A"}}`)); err != nil {
		t.Fatalf("PutItem: %v", err)
	}
	if err := store.DeleteItem(ctx, "Music", key); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	_, err = store.GetItem(ctx, "Music", key)
	if err != state.ErrItemNotFound {
		t.Fatalf("expected ErrItemNotFound, got %v", err)
	}
	if err := store.DeleteItem(ctx, "Music", key); err != nil {
		t.Fatalf("DeleteItem missing: %v", err)
	}
}

func TestSQLiteStore_resetDynamoDB(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutTable(ctx, "T", []byte(`{}`)); err != nil {
		t.Fatalf("PutTable: %v", err)
	}
	if err := store.PutItem(ctx, "T", `{"Id":{"S":"1"}}`, []byte(`{"Id":{"S":"1"}}`)); err != nil {
		t.Fatalf("PutItem: %v", err)
	}

	if err := store.ResetDynamoDB(ctx); err != nil {
		t.Fatalf("ResetDynamoDB: %v", err)
	}

	if _, err := store.GetTable(ctx, "T"); err != state.ErrTableNotFound {
		t.Fatalf("GetTable after reset: got %v", err)
	}
	if _, err := store.GetItem(ctx, "T", `{"Id":{"S":"1"}}`); err != state.ErrItemNotFound {
		t.Fatalf("GetItem after reset: got %v", err)
	}
}

func TestSQLiteStore_resetLocalState(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutTable(ctx, "T", []byte(`{}`)); err != nil {
		t.Fatalf("PutTable: %v", err)
	}
	if err := store.PutQueue(ctx, "q1", "http://127.0.0.1:4566/000000000000/q1", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutParameter(ctx, state.StoredParameter{Name: "/cfg/key", Type: "String", Value: "secret"}); err != nil {
		t.Fatalf("PutParameter: %v", err)
	}

	if err := store.ResetLocalState(ctx); err != nil {
		t.Fatalf("ResetLocalState: %v", err)
	}
	if _, err := store.GetTable(ctx, "T"); err != state.ErrTableNotFound {
		t.Fatalf("GetTable after reset: got %v", err)
	}
	if _, err := store.GetQueue(ctx, "q1"); err != state.ErrQueueNotFound {
		t.Fatalf("GetQueue after reset: got %v", err)
	}
	if _, err := store.GetParameter(ctx, "/cfg/key"); err != state.ErrParameterNotFound {
		t.Fatalf("GetParameter after reset: got %v", err)
	}
}
