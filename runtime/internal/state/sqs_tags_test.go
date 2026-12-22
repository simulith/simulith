package state_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestMergeQueueTagsLimit(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()
	const name = "tag-limit-q"
	if err := store.PutQueue(ctx, name, "http://127.0.0.1:4566/000000000000/"+name, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	incoming := make(map[string]string, 51)
	for i := 0; i < 51; i++ {
		incoming[fmt.Sprintf("key-%d", i)] = "v"
	}
	if err := store.MergeQueueTags(ctx, name, incoming); !errors.Is(err, state.ErrTooManyQueueTags) {
		t.Fatalf("expected ErrTooManyQueueTags, got %v", err)
	}
}
