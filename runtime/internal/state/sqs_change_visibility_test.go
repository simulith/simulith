package state_test

import (
	"errors"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestChangeMessageVisibility_successAndInvalid(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	const name = "vis-q"
	if err := store.PutQueue(ctx, name, "http://127.0.0.1:4566/000000000000/"+name, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: name, Body: "hello", MD5Body: "x", VisibleAfter: "2000-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	got, err := store.ReceiveMessages(ctx, name, 1, 3600, false)
	if err != nil || len(got) != 1 || got[0].ReceiptHandle == "" {
		t.Fatalf("receive: %+v err=%v", got, err)
	}
	handle := got[0].ReceiptHandle

	empty, err := store.ReceiveMessages(ctx, name, 1, 3600, false)
	if err != nil || len(empty) != 0 {
		t.Fatalf("expected hidden message, got %+v err=%v", empty, err)
	}

	if err := store.ChangeMessageVisibility(ctx, name, handle, 0); err != nil {
		t.Fatalf("ChangeMessageVisibility: %v", err)
	}

	visible, err := store.ReceiveMessages(ctx, name, 1, 3600, false)
	if err != nil || len(visible) != 1 {
		t.Fatalf("expected message visible again, got %+v err=%v", visible, err)
	}

	if err := store.ChangeMessageVisibility(ctx, name, "not-valid", 0); !errors.Is(err, state.ErrInvalidReceiptHandle) {
		t.Fatalf("invalid handle = %v", err)
	}
	if err := store.ChangeMessageVisibility(ctx, name, handle, 0); !errors.Is(err, state.ErrInvalidReceiptHandle) {
		t.Fatalf("stale handle = %v", err)
	}
}
