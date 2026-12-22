package state_test

import (
	"encoding/json"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestUpdateQueueAttributes_merge(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	if err := store.PutQueue(ctx, "set-q", "http://127.0.0.1:4566/000000000000/set-q",
		[]byte(`{"DelaySeconds":"5"}`)); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	if err := store.UpdateQueueAttributes(ctx, "set-q", map[string]string{
		"VisibilityTimeout": "120",
	}); err != nil {
		t.Fatalf("UpdateQueueAttributes: %v", err)
	}

	q, err := store.GetQueue(ctx, "set-q")
	if err != nil {
		t.Fatalf("GetQueue: %v", err)
	}
	if q.UpdatedAt == "" {
		t.Fatal("expected updated_at set")
	}
	var attrs map[string]string
	if err := json.Unmarshal(q.Attributes, &attrs); err != nil {
		t.Fatalf("json: %v", err)
	}
	if attrs["DelaySeconds"] != "5" || attrs["VisibilityTimeout"] != "120" {
		t.Fatalf("attributes = %+v", attrs)
	}
}

func TestUpdateQueueAttributes_notFound(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	err = store.UpdateQueueAttributes(t.Context(), "missing", map[string]string{"VisibilityTimeout": "30"})
	if err != state.ErrQueueNotFound {
		t.Fatalf("UpdateQueueAttributes = %v", err)
	}
}
