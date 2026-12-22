package state_test

import (
	"context"
	"errors"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestSQLiteStore_sqsQueueRoundTrip(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: t.TempDir() + "/state.db"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutQueue(ctx, "my-queue", "http://127.0.0.1:4566/000000000000/my-queue", []byte(`{"DelaySeconds":"0"}`)); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	got, err := store.GetQueue(ctx, "my-queue")
	if err != nil {
		t.Fatalf("GetQueue: %v", err)
	}
	if got.QueueURL != "http://127.0.0.1:4566/000000000000/my-queue" {
		t.Fatalf("url = %q", got.QueueURL)
	}
	if err := store.PutQueue(ctx, "my-queue", "http://example", nil); !errors.Is(err, state.ErrQueueExists) {
		t.Fatalf("expected ErrQueueExists, got %v", err)
	}
}

func TestSQLiteStore_sqsMessageRoundTrip(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: t.TempDir() + "/state.db"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutQueue(ctx, "q1", "http://127.0.0.1:4566/000000000000/q1", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	msg := state.StoredMessage{
		MessageID:    "mid-1",
		QueueName:    "q1",
		Body:         "hello",
		MD5Body:      "5d41402abc4b2a76b9719d911017c592",
		DelaySeconds: 0,
		VisibleAfter: "2026-05-29T00:00:00Z",
	}
	if err := store.PutMessage(ctx, msg); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}
	got, err := store.GetMessage(ctx, "mid-1")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if got.Body != "hello" || got.QueueName != "q1" {
		t.Fatalf("got = %+v", got)
	}
}

func TestSQLiteStore_receiveMessages_visibility(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: t.TempDir() + "/state.db"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutQueue(ctx, "q1", "http://127.0.0.1:4566/000000000000/q1", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	past := "2000-01-01T00:00:00Z"
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "mid-1", QueueName: "q1", Body: "hello", MD5Body: "x", VisibleAfter: past,
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	got, err := store.ReceiveMessages(ctx, "q1", 1, 3600, false)
	if err != nil {
		t.Fatalf("ReceiveMessages: %v", err)
	}
	if len(got) != 1 || got[0].Body != "hello" || got[0].ReceiptHandle == "" {
		t.Fatalf("first receive: %+v", got)
	}

	empty, err := store.ReceiveMessages(ctx, "q1", 1, 3600, false)
	if err != nil {
		t.Fatalf("second receive: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("expected no messages while hidden, got %d", len(empty))
	}
}

func TestSQLiteStore_deleteMessage(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: t.TempDir() + "/state.db"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutQueue(ctx, "q1", "http://127.0.0.1:4566/000000000000/q1", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "mid-1", QueueName: "q1", Body: "hello", MD5Body: "x", VisibleAfter: "2000-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	got, err := store.ReceiveMessages(ctx, "q1", 1, 0, false)
	if err != nil || len(got) != 1 || got[0].ReceiptHandle == "" {
		t.Fatalf("receive: %+v err=%v", got, err)
	}
	handle := got[0].ReceiptHandle

	deleted, err := store.DeleteMessage(ctx, "q1", handle)
	if err != nil || !deleted {
		t.Fatalf("DeleteMessage: deleted=%v err=%v", deleted, err)
	}
	if _, err := store.GetMessage(ctx, "mid-1"); !errors.Is(err, state.ErrMessageNotFound) {
		t.Fatalf("expected deleted, err=%v", err)
	}

	if _, err := store.DeleteMessage(ctx, "q1", "not-valid"); !errors.Is(err, state.ErrInvalidReceiptHandle) {
		t.Fatalf("expected ErrInvalidReceiptHandle, got %v", err)
	}
}

func TestSQLiteStore_clearSQS(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: t.TempDir() + "/state.db"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.PutQueue(ctx, "q1", "http://127.0.0.1:4566/000000000000/q1", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: "q1", Body: "x", MD5Body: "y", VisibleAfter: "2000-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}
	if err := store.ClearSQS(ctx); err != nil {
		t.Fatalf("ClearSQS: %v", err)
	}
	if _, err := store.GetQueue(ctx, "q1"); err != state.ErrQueueNotFound {
		t.Fatalf("expected queue cleared, got %v", err)
	}
}
