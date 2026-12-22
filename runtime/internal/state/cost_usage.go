package state

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// CostUsageRow is one aggregated usage bucket for a calendar day (UTC).
type CostUsageRow struct {
	Day        string
	AWSService string
	UsageType  string
	Quantity   float64
	Unit       string
}

// FixedUsagePrefix marks inventory / always-on estimate rows (replaced daily, not incremented).
const FixedUsagePrefix = "Fixed:"

// CostUsageStore records and queries local AWS cost estimate inputs.
type CostUsageStore interface {
	AddCostUsage(ctx context.Context, day, awsService, usageType, unit string, quantity float64) error
	ReplaceFixedCostUsageForDay(ctx context.Context, day string, rows []CostUsageRow) error
	ListCostUsage(ctx context.Context, startDay, endDayExclusive string) ([]CostUsageRow, error)
	ListCostUsageMonths(ctx context.Context) ([]string, error)
	ClearCostUsage(ctx context.Context) error
}

// AddCostUsage increments usage for the given UTC day bucket.
func (s *SQLiteStore) AddCostUsage(ctx context.Context, day, awsService, usageType, unit string, quantity float64) error {
	if s == nil || s.db == nil || quantity <= 0 {
		return nil
	}
	if day == "" {
		day = time.Now().UTC().Format("2006-01-02")
	}
	if unit == "" {
		unit = "Requests"
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO cost_usage_daily (day, aws_service, usage_type, quantity, unit)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(day, aws_service, usage_type) DO UPDATE SET
  quantity = quantity + excluded.quantity,
  unit = excluded.unit
`, day, awsService, usageType, quantity, unit)
	return err
}

// ListCostUsage returns rows with day >= startDay and day < endDayExclusive (YYYY-MM-DD).
func (s *SQLiteStore) ListCostUsage(ctx context.Context, startDay, endDayExclusive string) ([]CostUsageRow, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT day, aws_service, usage_type, quantity, unit
FROM cost_usage_daily
WHERE day >= ? AND day < ?
ORDER BY day ASC, aws_service ASC, usage_type ASC
`, startDay, endDayExclusive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CostUsageRow
	for rows.Next() {
		var row CostUsageRow
		if err := rows.Scan(&row.Day, &row.AWSService, &row.UsageType, &row.Quantity, &row.Unit); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ListCostUsageMonths returns distinct YYYY-MM months present in usage data (desc).
func (s *SQLiteStore) ListCostUsageMonths(ctx context.Context) ([]string, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT DISTINCT substr(day, 1, 7) AS ym
FROM cost_usage_daily
ORDER BY ym DESC
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var ym string
		if err := rows.Scan(&ym); err != nil {
			return nil, err
		}
		out = append(out, ym)
	}
	return out, rows.Err()
}

// ReplaceFixedCostUsageForDay overwrites inventory-backed rows for a UTC day.
func (s *SQLiteStore) ReplaceFixedCostUsageForDay(ctx context.Context, day string, rows []CostUsageRow) error {
	if s == nil || s.db == nil {
		return nil
	}
	if day == "" {
		day = time.Now().UTC().Format("2006-01-02")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM cost_usage_daily WHERE day = ? AND usage_type LIKE ?`, day, FixedUsagePrefix+"%"); err != nil {
		return err
	}
	for _, r := range rows {
		if r.Quantity <= 0 {
			continue
		}
		usageType := r.UsageType
		if !strings.HasPrefix(usageType, FixedUsagePrefix) {
			usageType = FixedUsagePrefix + usageType
		}
		unit := r.Unit
		if unit == "" {
			unit = "Count"
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO cost_usage_daily (day, aws_service, usage_type, quantity, unit)
VALUES (?, ?, ?, ?, ?)
`, day, r.AWSService, usageType, r.Quantity, unit); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ClearCostUsage removes all recorded usage (e.g. on local reset).
func (s *SQLiteStore) ClearCostUsage(ctx context.Context) error {
	if s == nil || s.db == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM cost_usage_daily`)
	return err
}

// SumCostUsageByService returns total quantity per aws_service in range.
func (s *SQLiteStore) SumCostUsageByService(ctx context.Context, startDay, endDayExclusive string) (map[string][]CostUsageRow, error) {
	rows, err := s.ListCostUsage(ctx, startDay, endDayExclusive)
	if err != nil {
		return nil, err
	}
	byDay := make(map[string][]CostUsageRow)
	for _, r := range rows {
		byDay[r.Day] = append(byDay[r.Day], r)
	}
	return byDay, nil
}

// EnsureCostUsageTable exists for tests using raw DB handles.
func EnsureCostUsageTable(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS cost_usage_daily (
	day TEXT NOT NULL,
	aws_service TEXT NOT NULL,
	usage_type TEXT NOT NULL,
	quantity REAL NOT NULL DEFAULT 0,
	unit TEXT NOT NULL DEFAULT 'Requests',
	PRIMARY KEY (day, aws_service, usage_type)
)`)
	if err != nil {
		return fmt.Errorf("cost_usage_daily: %w", err)
	}
	return nil
}
