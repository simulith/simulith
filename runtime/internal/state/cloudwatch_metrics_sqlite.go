package state

import (
	"context"
	"sort"
	"strings"
)

func (s *SQLiteStore) PutMetricDatapoints(ctx context.Context, points []StoredCloudWatchMetricDatapoint) error {
	if len(points) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO cloudwatch_metric_datapoints (namespace, metric_name, dimensions_json, timestamp_ms, value, unit)
VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i := range points {
		p := points[i]
		if _, err := stmt.ExecContext(ctx, p.Namespace, p.MetricName, p.DimensionsJSON, p.TimestampMs, p.Value, p.Unit); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) ListMetrics(ctx context.Context, namespace, metricNamePrefix string, dimensions []StoredCloudWatchMetricDimension) ([]StoredCloudWatchMetricDatapoint, error) {
	dimJSON, err := CanonicalDimensionsJSON(dimensions)
	if err != nil {
		return nil, err
	}
	query := `
SELECT namespace, metric_name, dimensions_json, MIN(timestamp_ms), 0, ''
FROM cloudwatch_metric_datapoints
WHERE 1=1`
	args := []any{}
	if namespace != "" {
		query += " AND namespace = ?"
		args = append(args, namespace)
	}
	if metricNamePrefix != "" {
		query += " AND metric_name LIKE ? ESCAPE '\\'"
		args = append(args, strings.ReplaceAll(metricNamePrefix, "%", "\\%")+"%")
	}
	if len(dimensions) > 0 {
		query += " AND dimensions_json = ?"
		args = append(args, dimJSON)
	}
	query += " GROUP BY namespace, metric_name, dimensions_json ORDER BY namespace, metric_name"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredCloudWatchMetricDatapoint
	for rows.Next() {
		var p StoredCloudWatchMetricDatapoint
		if err := rows.Scan(&p.Namespace, &p.MetricName, &p.DimensionsJSON, &p.TimestampMs, &p.Value, &p.Unit); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetMetricStatistics(ctx context.Context, namespace, metricName, dimensionsJSON string, startMs, endMs int64, periodSec int, statistics []string) ([]map[string]any, error) {
	if periodSec <= 0 {
		periodSec = 60
	}
	periodMs := int64(periodSec) * 1000
	query := `
SELECT timestamp_ms, value, unit
FROM cloudwatch_metric_datapoints
WHERE namespace = ? AND metric_name = ? AND dimensions_json = ?`
	args := []any{namespace, metricName, dimensionsJSON}
	if startMs > 0 {
		query += " AND timestamp_ms >= ?"
		args = append(args, startMs)
	}
	if endMs > 0 {
		query += " AND timestamp_ms <= ?"
		args = append(args, endMs)
	}
	query += " ORDER BY timestamp_ms ASC"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type bucket struct {
		startMs int64
		values  []float64
		unit    string
	}
	buckets := map[int64]*bucket{}
	var unit string
	for rows.Next() {
		var ts int64
		var val float64
		var rowUnit string
		if err := rows.Scan(&ts, &val, &rowUnit); err != nil {
			return nil, err
		}
		if unit == "" && rowUnit != "" {
			unit = rowUnit
		}
		start := (ts / periodMs) * periodMs
		b, ok := buckets[start]
		if !ok {
			b = &bucket{startMs: start, unit: rowUnit}
			buckets[start] = b
		}
		b.values = append(b.values, val)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	starts := make([]int64, 0, len(buckets))
	for k := range buckets {
		starts = append(starts, k)
	}
	sort.Slice(starts, func(i, j int) bool { return starts[i] < starts[j] })

	statSet := map[string]struct{}{}
	for _, st := range statistics {
		statSet[strings.TrimSpace(st)] = struct{}{}
	}
	if len(statSet) == 0 {
		statSet["Average"] = struct{}{}
	}

	out := make([]map[string]any, 0, len(starts))
	for _, start := range starts {
		b := buckets[start]
		if len(b.values) == 0 {
			continue
		}
		sum := 0.0
		min := b.values[0]
		max := b.values[0]
		for _, v := range b.values {
			sum += v
			if v < min {
				min = v
			}
			if v > max {
				max = v
			}
		}
		avg := sum / float64(len(b.values))
		dp := map[string]any{
			"Timestamp": start,
			"Unit":      firstNonEmpty(b.unit, unit, "None"),
		}
		if _, ok := statSet["SampleCount"]; ok {
			dp["SampleCount"] = float64(len(b.values))
		}
		if _, ok := statSet["Sum"]; ok {
			dp["Sum"] = sum
		}
		if _, ok := statSet["Average"]; ok {
			dp["Average"] = avg
		}
		if _, ok := statSet["Minimum"]; ok {
			dp["Minimum"] = min
		}
		if _, ok := statSet["Maximum"]; ok {
			dp["Maximum"] = max
		}
		out = append(out, dp)
	}
	return out, nil
}

func (s *SQLiteStore) ClearCloudWatchMetrics(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM cloudwatch_metric_datapoints`)
	return err
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
