package state_test

import (
	"context"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestCloudWatchAlarms_putDescribeDelete(t *testing.T) {
	t.Parallel()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	now := time.Now().UTC().UnixMilli()
	alarm := state.StoredCloudWatchAlarm{
		AlarmName:          "cpu-high",
		AlarmDescription:   "demo alarm",
		ActionsEnabled:     true,
		OKActionsJSON:      "[]",
		AlarmActionsJSON:   `["arn:aws:sns:us-east-1:000000000000:demo"]`,
		StateValue:         "INSUFFICIENT_DATA",
		StateReason:        "Unchecked: Initial alarm creation",
		StateUpdatedMs:     now,
		MetricName:         "CPUUtilization",
		Namespace:          "AWS/EC2",
		Statistic:          "Average",
		DimensionsJSON:     "[]",
		Period:             300,
		EvaluationPeriods:  1,
		Threshold:          80,
		ComparisonOperator: "GreaterThanThreshold",
		TreatMissingData:   "missing",
		Unit:               "Percent",
	}
	if err := store.PutMetricAlarm(ctx, alarm); err != nil {
		t.Fatalf("PutMetricAlarm: %v", err)
	}

	rows, err := store.DescribeAlarms(ctx, nil)
	if err != nil {
		t.Fatalf("DescribeAlarms: %v", err)
	}
	if len(rows) != 1 || rows[0].AlarmName != "cpu-high" {
		t.Fatalf("DescribeAlarms all: %+v", rows)
	}

	filtered, err := store.DescribeAlarms(ctx, []string{"missing", "cpu-high"})
	if err != nil {
		t.Fatalf("DescribeAlarms filtered: %v", err)
	}
	if len(filtered) != 1 {
		t.Fatalf("expected 1 filtered alarm, got %d", len(filtered))
	}

	alarm.Threshold = 90
	if err := store.PutMetricAlarm(ctx, alarm); err != nil {
		t.Fatalf("PutMetricAlarm update: %v", err)
	}
	updated, err := store.DescribeAlarms(ctx, []string{"cpu-high"})
	if err != nil || len(updated) != 1 || updated[0].Threshold != 90 {
		t.Fatalf("update threshold: %+v err=%v", updated, err)
	}

	if err := store.DeleteAlarms(ctx, []string{"cpu-high"}); err != nil {
		t.Fatalf("DeleteAlarms: %v", err)
	}
	after, err := store.DescribeAlarms(ctx, nil)
	if err != nil || len(after) != 0 {
		t.Fatalf("expected empty after delete, got %+v err=%v", after, err)
	}
}
