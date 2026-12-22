package state_test

import (
	"context"
	"errors"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestSSMStore_putGet_persistsAcrossReopen(t *testing.T) {
	t.Parallel()

	path := t.TempDir() + "/state.db"
	ctx := context.Background()

	store1, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	if err := store1.PutParameter(ctx, state.StoredParameter{
		Name:  "/app/dev/api-url",
		Type:  "String",
		Value: "http://localhost:8080",
	}); err != nil {
		t.Fatalf("PutParameter: %v", err)
	}
	_ = store1.Close()

	store2, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { _ = store2.Close() })

	got, err := store2.GetParameter(ctx, "/app/dev/api-url")
	if err != nil {
		t.Fatalf("GetParameter: %v", err)
	}
	if got.Value != "http://localhost:8080" || got.Version != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestSSMStore_putParameter_incrementsVersion(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	name := "/test/param"
	if err := store.PutParameter(ctx, state.StoredParameter{Name: name, Type: "String", Value: "v1"}); err != nil {
		t.Fatalf("PutParameter v1: %v", err)
	}
	if err := store.PutParameter(ctx, state.StoredParameter{Name: name, Type: "String", Value: "v2"}); err != nil {
		t.Fatalf("PutParameter v2: %v", err)
	}
	got, err := store.GetParameter(ctx, name)
	if err != nil {
		t.Fatalf("GetParameter: %v", err)
	}
	if got.Version != 2 || got.Value != "v2" {
		t.Fatalf("got %+v", got)
	}
}

func TestSSMStore_deleteAndList(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutParameter(ctx, state.StoredParameter{Name: "/a", Type: "String", Value: "1"}); err != nil {
		t.Fatalf("PutParameter: %v", err)
	}
	if err := store.PutParameter(ctx, state.StoredParameter{Name: "/b", Type: "String", Value: "2"}); err != nil {
		t.Fatalf("PutParameter: %v", err)
	}

	names, err := store.ListParameterNames(ctx)
	if err != nil {
		t.Fatalf("ListParameterNames: %v", err)
	}
	if len(names) != 2 || names[0] != "/a" {
		t.Fatalf("names = %v", names)
	}

	deleted, err := store.DeleteParameter(ctx, "/a")
	if err != nil || !deleted {
		t.Fatalf("DeleteParameter: deleted=%v err=%v", deleted, err)
	}
	if _, err := store.GetParameter(ctx, "/a"); !errors.Is(err, state.ErrParameterNotFound) {
		t.Fatalf("expected ErrParameterNotFound, got %v", err)
	}
}

func TestSSMStore_resetClearsParameters(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutParameter(ctx, state.StoredParameter{Name: "/x", Type: "String", Value: "y"}); err != nil {
		t.Fatalf("PutParameter: %v", err)
	}
	if err := store.ResetLocalState(ctx); err != nil {
		t.Fatalf("ResetLocalState: %v", err)
	}
	if _, err := store.GetParameter(ctx, "/x"); !errors.Is(err, state.ErrParameterNotFound) {
		t.Fatalf("expected empty SSM after reset, got %v", err)
	}
}
