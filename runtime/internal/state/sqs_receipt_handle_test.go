package state_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestReceiveMessages_opaqueReceiptHandleDefault(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if err := store.PutQueue(ctx, "q1", "http://127.0.0.1:4566/000000000000/q1", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "mid-1", QueueName: "q1", Body: "hello", MD5Body: "x", VisibleAfter: "2000-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	got, err := store.ReceiveMessages(ctx, "q1", 1, 30, false)
	if err != nil || len(got) != 1 {
		t.Fatalf("receive: %+v err=%v", got, err)
	}
	handle := got[0].ReceiptHandle
	if strings.HasPrefix(handle, "simulith:") {
		t.Fatalf("expected opaque handle, got %q", handle)
	}
	if len(handle) < 80 {
		t.Fatalf("handle too short: len=%d", len(handle))
	}

	deleted, err := store.DeleteMessage(ctx, "q1", handle)
	if err != nil || !deleted {
		t.Fatalf("DeleteMessage opaque: deleted=%v err=%v", deleted, err)
	}
}

func TestDeleteMessage_legacyReceiptHandleAccept(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if err := store.PutQueue(ctx, "q1", "http://127.0.0.1:4566/000000000000/q1", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	legacy := "simulith:mid-legacy:1:deadbeef"
	if err := store.PutStoredMessage(ctx, state.StoredMessage{
		MessageID: "mid-legacy", QueueName: "q1", Body: "x", MD5Body: "y",
		VisibleAfter: "2099-01-01T00:00:00Z", ReceiveCount: 1, ReceiptHandle: legacy,
	}); err != nil {
		t.Fatalf("PutStoredMessage: %v", err)
	}

	deleted, err := store.DeleteMessage(ctx, "q1", legacy)
	if err != nil || !deleted {
		t.Fatalf("DeleteMessage legacy: deleted=%v err=%v", deleted, err)
	}
}

func TestReceiveMessages_legacyEmitEnv(t *testing.T) {
	t.Setenv("SIMULITH_SQS_RECEIPT_HANDLE_FORMAT", "legacy")
	ctx := context.Background()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if err := store.PutQueue(ctx, "q1", "http://127.0.0.1:4566/000000000000/q1", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "mid-1", QueueName: "q1", Body: "hello", MD5Body: "x", VisibleAfter: "2000-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	got, err := store.ReceiveMessages(ctx, "q1", 1, 30, false)
	if err != nil || len(got) != 1 {
		t.Fatalf("receive: %+v err=%v", got, err)
	}
	if !strings.HasPrefix(got[0].ReceiptHandle, "simulith:") {
		t.Fatalf("expected legacy emit, got %q", got[0].ReceiptHandle)
	}
}

func TestDeleteMessage_shortHandleInvalid(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if err := store.PutQueue(ctx, "q1", "http://127.0.0.1:4566/000000000000/q1", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if _, err := store.DeleteMessage(ctx, "q1", "not-valid"); !errors.Is(err, state.ErrInvalidReceiptHandle) {
		t.Fatalf("expected ErrInvalidReceiptHandle, got %v", err)
	}
}
