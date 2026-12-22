package state_test

import (
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestDeleteQueue_tombstonesQueueAndRemovesMessages(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	if err := store.PutQueue(ctx, "del-q", "http://127.0.0.1:4566/000000000000/del-q", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "msg-1", QueueName: "del-q", Body: "hi", MD5Body: "x",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	counts, err := store.GetQueueMessageCounts(ctx, "del-q")
	if err != nil || counts.Available != 1 {
		t.Fatalf("message counts = %+v err=%v", counts, err)
	}

	if err := store.DeleteQueue(ctx, "del-q"); err != nil {
		t.Fatalf("DeleteQueue: %v", err)
	}

	queue, err := store.GetQueue(ctx, "del-q")
	if err != nil {
		t.Fatalf("GetQueue after delete = %v", err)
	}
	if !queue.IsDeleting() {
		t.Fatalf("expected deleting tombstone, got DeletedAt=%q", queue.DeletedAt)
	}

	if _, err := state.ActiveQueue(ctx, store, "del-q"); err != state.ErrQueueNotFound {
		t.Fatalf("ActiveQueue after delete = %v", err)
	}

	counts, err = store.GetQueueMessageCounts(ctx, "del-q")
	if err != nil {
		t.Fatalf("GetQueueMessageCounts: %v", err)
	}
	if counts.Available != 0 || counts.NotVisible != 0 || counts.Delayed != 0 {
		t.Fatalf("messages after delete = %+v", counts)
	}

	if err := store.DeleteQueue(ctx, "del-q"); err != nil {
		t.Fatalf("DeleteQueue idempotent: %v", err)
	}
}

func TestDeleteQueue_purgesAfterGraceWindow(t *testing.T) {
	t.Setenv("SIMULITH_SQS_DELETE_GRACE_SECONDS", "0")

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	if err := store.PutQueue(ctx, "grace-q", "http://127.0.0.1:4566/000000000000/grace-q", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.DeleteQueue(ctx, "grace-q"); err != nil {
		t.Fatalf("DeleteQueue: %v", err)
	}
	if _, err := store.GetQueue(ctx, "grace-q"); err != state.ErrQueueNotFound {
		t.Fatalf("GetQueue after grace purge = %v", err)
	}
}

func TestDeleteQueue_notFound(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if err := store.DeleteQueue(t.Context(), "missing"); err != state.ErrQueueNotFound {
		t.Fatalf("DeleteQueue = %v", err)
	}
}

func TestListQueues_excludesDeletingQueues(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	activeURL := "http://127.0.0.1:4566/000000000000/active-q"
	deletingURL := "http://127.0.0.1:4566/000000000000/deleting-q"
	if err := store.PutQueue(ctx, "active-q", activeURL, nil); err != nil {
		t.Fatalf("PutQueue active: %v", err)
	}
	if err := store.PutQueue(ctx, "deleting-q", deletingURL, nil); err != nil {
		t.Fatalf("PutQueue deleting: %v", err)
	}
	if err := store.DeleteQueue(ctx, "deleting-q"); err != nil {
		t.Fatalf("DeleteQueue: %v", err)
	}

	page, err := store.ListQueues(ctx, state.ListQueuesFilter{})
	if err != nil {
		t.Fatalf("ListQueues: %v", err)
	}
	if len(page.QueueURLs) != 1 || page.QueueURLs[0] != activeURL {
		t.Fatalf("ListQueues = %#v", page.QueueURLs)
	}
}
