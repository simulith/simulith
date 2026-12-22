package state_test

import (
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestListTables_empty(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	page, err := store.ListTables(t.Context(), state.ListTablesFilter{})
	if err != nil {
		t.Fatalf("ListTables: %v", err)
	}
	if len(page.TableNames) != 0 || page.LastEvaluatedTableName != "" {
		t.Fatalf("page = %+v", page)
	}
}

func TestListTables_orderedNames(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	for _, name := range []string{"Charlie", "Alpha", "Bravo"} {
		if err := store.PutTable(ctx, name, []byte(`{}`)); err != nil {
			t.Fatalf("PutTable %s: %v", name, err)
		}
	}

	page, err := store.ListTables(ctx, state.ListTablesFilter{Limit: 10})
	if err != nil {
		t.Fatalf("ListTables: %v", err)
	}
	if len(page.TableNames) != 3 {
		t.Fatalf("names = %v", page.TableNames)
	}
	if page.TableNames[0] != "Alpha" || page.TableNames[1] != "Bravo" || page.TableNames[2] != "Charlie" {
		t.Fatalf("order = %v", page.TableNames)
	}
}

func TestListTables_exclusiveStartAndLimit(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	for _, name := range []string{"A", "B", "C"} {
		if err := store.PutTable(ctx, name, []byte(`{}`)); err != nil {
			t.Fatalf("PutTable: %v", err)
		}
	}

	page1, err := store.ListTables(ctx, state.ListTablesFilter{Limit: 1})
	if err != nil {
		t.Fatalf("ListTables page1: %v", err)
	}
	if len(page1.TableNames) != 1 || page1.TableNames[0] != "A" || page1.LastEvaluatedTableName != "A" {
		t.Fatalf("page1 = %+v", page1)
	}

	page2, err := store.ListTables(ctx, state.ListTablesFilter{
		ExclusiveStartTableName: page1.LastEvaluatedTableName,
		Limit:                   2,
	})
	if err != nil {
		t.Fatalf("ListTables page2: %v", err)
	}
	if len(page2.TableNames) != 2 || page2.TableNames[0] != "B" || page2.TableNames[1] != "C" {
		t.Fatalf("page2 = %+v", page2)
	}
	if page2.LastEvaluatedTableName != "" {
		t.Fatalf("page2 last = %q", page2.LastEvaluatedTableName)
	}
}
