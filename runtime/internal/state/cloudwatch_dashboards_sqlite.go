package state

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

const putDashboardSQL = `
INSERT INTO cloudwatch_dashboards (dashboard_name, dashboard_body, last_modified_ms)
VALUES (?, ?, ?)
ON CONFLICT(dashboard_name) DO UPDATE SET
	dashboard_body = excluded.dashboard_body,
	last_modified_ms = excluded.last_modified_ms
`

func (s *SQLiteStore) PutDashboard(ctx context.Context, dashboard StoredCloudWatchDashboard) error {
	_, err := s.db.ExecContext(ctx, putDashboardSQL,
		dashboard.DashboardName,
		dashboard.DashboardBody,
		dashboard.LastModifiedMs,
	)
	return err
}

func (s *SQLiteStore) GetDashboard(ctx context.Context, name string) (StoredCloudWatchDashboard, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT dashboard_name, dashboard_body, last_modified_ms
FROM cloudwatch_dashboards
WHERE dashboard_name = ?`, name)
	var item StoredCloudWatchDashboard
	if err := row.Scan(&item.DashboardName, &item.DashboardBody, &item.LastModifiedMs); err != nil {
		if err == sql.ErrNoRows {
			return StoredCloudWatchDashboard{}, err
		}
		return StoredCloudWatchDashboard{}, err
	}
	return item, nil
}

func (s *SQLiteStore) ListDashboards(ctx context.Context, namePrefix string) ([]StoredCloudWatchDashboard, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if strings.TrimSpace(namePrefix) == "" {
		rows, err = s.db.QueryContext(ctx, listDashboardsSQL+" ORDER BY dashboard_name")
	} else {
		rows, err = s.db.QueryContext(ctx, listDashboardsSQL+" WHERE dashboard_name LIKE ? ORDER BY dashboard_name", namePrefix+"%")
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCloudWatchDashboards(rows)
}

const listDashboardsSQL = `
SELECT dashboard_name, dashboard_body, last_modified_ms
FROM cloudwatch_dashboards
`

func scanCloudWatchDashboards(rows *sql.Rows) ([]StoredCloudWatchDashboard, error) {
	var out []StoredCloudWatchDashboard
	for rows.Next() {
		var item StoredCloudWatchDashboard
		if err := rows.Scan(&item.DashboardName, &item.DashboardBody, &item.LastModifiedMs); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) DeleteDashboards(ctx context.Context, names []string) error {
	if len(names) == 0 {
		return nil
	}
	placeholders := make([]string, len(names))
	args := make([]any, len(names))
	for i, name := range names {
		placeholders[i] = "?"
		args[i] = name
	}
	q := fmt.Sprintf(`DELETE FROM cloudwatch_dashboards WHERE dashboard_name IN (%s)`, strings.Join(placeholders, ","))
	_, err := s.db.ExecContext(ctx, q, args...)
	return err
}

func (s *SQLiteStore) ClearCloudWatchDashboards(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM cloudwatch_dashboards`)
	return err
}
