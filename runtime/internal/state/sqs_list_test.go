package state_test

import (
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestListQueues_prefixAndPagination(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	for _, q := range []struct{ name, url string }{
		{"alpha", "http://127.0.0.1:4566/000000000000/alpha"},
		{"beta", "http://127.0.0.1:4566/000000000000/beta"},
		{"demo-queue", "http://127.0.0.1:4566/000000000000/demo-queue"},
	} {
		if err := store.PutQueue(ctx, q.name, q.url, nil); err != nil {
			t.Fatalf("PutQueue %s: %v", q.name, err)
		}
	}

	all, err := store.ListQueues(ctx, state.ListQueuesFilter{})
	if err != nil {
		t.Fatalf("ListQueues: %v", err)
	}
	if len(all.QueueURLs) != 3 {
		t.Fatalf("expected 3 urls, got %d", len(all.QueueURLs))
	}

	demo, err := store.ListQueues(ctx, state.ListQueuesFilter{NamePrefix: "demo"})
	if err != nil {
		t.Fatalf("ListQueues prefix: %v", err)
	}
	if len(demo.QueueURLs) != 1 || demo.QueueURLs[0] != "http://127.0.0.1:4566/000000000000/demo-queue" {
		t.Fatalf("demo prefix = %+v", demo)
	}

	page1, err := store.ListQueues(ctx, state.ListQueuesFilter{MaxResults: 2, Offset: 0})
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	if len(page1.QueueURLs) != 2 || page1.NextToken != "2" {
		t.Fatalf("page1 = %+v", page1)
	}

	offset, err := state.ParseListQueuesOffset(page1.NextToken)
	if err != nil {
		t.Fatalf("ParseListQueuesOffset: %v", err)
	}
	page2, err := store.ListQueues(ctx, state.ListQueuesFilter{MaxResults: 2, Offset: offset})
	if err != nil {
		t.Fatalf("page2: %v", err)
	}
	if len(page2.QueueURLs) != 1 || page2.NextToken != "" {
		t.Fatalf("page2 = %+v", page2)
	}
}
