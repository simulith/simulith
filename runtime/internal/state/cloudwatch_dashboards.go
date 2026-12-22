package state

import "context"

// StoredCloudWatchDashboard is a persisted CloudWatch dashboard definition.
type StoredCloudWatchDashboard struct {
	DashboardName  string
	DashboardBody  string
	LastModifiedMs int64
}

// CloudWatchDashboardsStore persists CloudWatch dashboards.
type CloudWatchDashboardsStore interface {
	PutDashboard(ctx context.Context, dashboard StoredCloudWatchDashboard) error
	GetDashboard(ctx context.Context, name string) (StoredCloudWatchDashboard, error)
	ListDashboards(ctx context.Context, namePrefix string) ([]StoredCloudWatchDashboard, error)
	DeleteDashboards(ctx context.Context, names []string) error
	ClearCloudWatchDashboards(ctx context.Context) error
}
