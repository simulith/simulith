package state_test

import (
	"context"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestCloudWatchDashboards_putGetListDelete(t *testing.T) {
	t.Parallel()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	now := time.Now().UTC().UnixMilli()
	body := `{"widgets":[]}`
	if err := store.PutDashboard(ctx, state.StoredCloudWatchDashboard{
		DashboardName:  "ops-overview",
		DashboardBody:  body,
		LastModifiedMs: now,
	}); err != nil {
		t.Fatalf("PutDashboard: %v", err)
	}

	got, err := store.GetDashboard(ctx, "ops-overview")
	if err != nil {
		t.Fatalf("GetDashboard: %v", err)
	}
	if got.DashboardBody != body {
		t.Fatalf("GetDashboard body=%q", got.DashboardBody)
	}

	if err := store.PutDashboard(ctx, state.StoredCloudWatchDashboard{
		DashboardName:  "ops-detail",
		DashboardBody:  body,
		LastModifiedMs: now,
	}); err != nil {
		t.Fatalf("PutDashboard detail: %v", err)
	}

	all, err := store.ListDashboards(ctx, "")
	if err != nil || len(all) != 2 {
		t.Fatalf("ListDashboards all: len=%d err=%v", len(all), err)
	}

	prefixed, err := store.ListDashboards(ctx, "ops-")
	if err != nil || len(prefixed) != 2 {
		t.Fatalf("ListDashboards prefix: len=%d err=%v", len(prefixed), err)
	}

	if err := store.DeleteDashboards(ctx, []string{"ops-overview"}); err != nil {
		t.Fatalf("DeleteDashboards: %v", err)
	}
	remaining, err := store.ListDashboards(ctx, "")
	if err != nil || len(remaining) != 1 || remaining[0].DashboardName != "ops-detail" {
		t.Fatalf("after delete: %+v err=%v", remaining, err)
	}
}
