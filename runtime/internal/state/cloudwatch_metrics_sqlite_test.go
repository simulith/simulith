package state_test

import (
	"context"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestCloudWatchMetrics_getStatistics(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	ts := time.Now().UTC().UnixMilli()
	if err := store.PutMetricDatapoints(ctx, []state.StoredCloudWatchMetricDatapoint{{
		Namespace: "Simulith/Test", MetricName: "Latency", DimensionsJSON: "[]",
		TimestampMs: ts, Value: 42, Unit: "Milliseconds",
	}}); err != nil {
		t.Fatalf("PutMetricDatapoints: %v", err)
	}
	dps, err := store.GetMetricStatistics(ctx, "Simulith/Test", "Latency", "[]", ts-60000, ts+60000, 60, []string{"Average"})
	if err != nil {
		t.Fatalf("GetMetricStatistics: %v", err)
	}
	if len(dps) == 0 {
		t.Fatalf("expected datapoints, got 0")
	}
}
