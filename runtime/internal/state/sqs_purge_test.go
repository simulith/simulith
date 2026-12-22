package state_test

import (
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestPurgeQueue_removesMessagesKeepsQueue(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	const name = "purge-q"
	if err := store.PutQueue(ctx, name, "http://127.0.0.1:4566/000000000000/"+name, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: name, Body: "hello", MD5Body: "x", VisibleAfter: time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	if err := store.PurgeQueue(ctx, name); err != nil {
		t.Fatalf("PurgeQueue: %v", err)
	}
	if _, err := store.GetQueue(ctx, name); err != nil {
		t.Fatalf("GetQueue after purge: %v", err)
	}
	counts, err := store.GetQueueMessageCounts(ctx, name)
	if err != nil {
		t.Fatalf("GetQueueMessageCounts: %v", err)
	}
	if counts.Available+counts.NotVisible+counts.Delayed != 0 {
		t.Fatalf("expected empty queue, got %+v", counts)
	}
}

func TestPurgeQueue_throttle(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	const name = "purge-throttle"
	if err := store.PutQueue(ctx, name, "http://127.0.0.1:4566/000000000000/"+name, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PurgeQueue(ctx, name); err != nil {
		t.Fatalf("first PurgeQueue: %v", err)
	}
	if err := store.PurgeQueue(ctx, name); err != state.ErrPurgeQueueInProgress {
		t.Fatalf("second PurgeQueue = %v, want ErrPurgeQueueInProgress", err)
	}
}

func TestPurgeQueue_queueNotFound(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if err := store.PurgeQueue(t.Context(), "missing"); err != state.ErrQueueNotFound {
		t.Fatalf("PurgeQueue = %v", err)
	}
}
