package state

import (
	"context"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
)

func TestSQLiteStore_FilterLogEvents(t *testing.T) {
	t.Parallel()
	store, err := OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	group := "/test/filter"
	streamA := "stream-a"
	streamB := "stream-b"
	if err := store.PutLogGroup(ctx, StoredCloudWatchLogGroup{Name: group, ARN: "arn:test", CreationTime: 1}); err != nil {
		t.Fatalf("PutLogGroup: %v", err)
	}
	for _, stream := range []string{streamA, streamB} {
		if err := store.PutLogStream(ctx, StoredCloudWatchLogStream{
			LogGroupName: group,
			Name:         stream,
			ARN:          "arn:test:" + stream,
			CreationTime: 1,
		}); err != nil {
			t.Fatalf("PutLogStream %s: %v", stream, err)
		}
	}
	if _, err := store.AppendLogEvents(ctx, group, streamA, []StoredCloudWatchLogEvent{
		{TimestampMs: 100, Message: "hello world"},
	}, ""); err != nil {
		t.Fatalf("AppendLogEvents a: %v", err)
	}
	if _, err := store.AppendLogEvents(ctx, group, streamB, []StoredCloudWatchLogEvent{
		{TimestampMs: 200, Message: "error path"},
	}, ""); err != nil {
		t.Fatalf("AppendLogEvents b: %v", err)
	}

	filtered, err := store.FilterLogEvents(ctx, group, CloudWatchFilterLogEventsParams{
		FilterPattern: "error",
		Limit:         10,
	})
	if err != nil {
		t.Fatalf("FilterLogEvents: %v", err)
	}
	if len(filtered) != 1 || filtered[0].LogStreamName != streamB {
		t.Fatalf("unexpected filtered events: %+v", filtered)
	}

	prefixFiltered, err := store.FilterLogEvents(ctx, group, CloudWatchFilterLogEventsParams{
		LogStreamNamePrefix: "stream-a",
		Limit:               10,
	})
	if err != nil {
		t.Fatalf("FilterLogEvents prefix: %v", err)
	}
	if len(prefixFiltered) != 1 || prefixFiltered[0].LogStreamName != streamA {
		t.Fatalf("unexpected prefix filtered events: %+v", prefixFiltered)
	}
}
