package state

import (
	"context"
	"encoding/json"
	"sort"
)

// StoredCloudWatchMetricDimension is a metric dimension name/value pair.
type StoredCloudWatchMetricDimension struct {
	Name  string
	Value string
}

// StoredCloudWatchMetricDatapoint is one published metric value.
type StoredCloudWatchMetricDatapoint struct {
	Namespace      string
	MetricName     string
	DimensionsJSON string
	TimestampMs    int64
	Value          float64
	Unit           string
}

// CloudWatchMetricsStore persists custom metric datapoints.
type CloudWatchMetricsStore interface {
	PutMetricDatapoints(ctx context.Context, points []StoredCloudWatchMetricDatapoint) error
	ListMetrics(ctx context.Context, namespace, metricNamePrefix string, dimensions []StoredCloudWatchMetricDimension) ([]StoredCloudWatchMetricDatapoint, error)
	GetMetricStatistics(ctx context.Context, namespace, metricName, dimensionsJSON string, startMs, endMs int64, periodSec int, statistics []string) ([]map[string]any, error)
	ClearCloudWatchMetrics(ctx context.Context) error
}

// CanonicalDimensionsJSON sorts dimensions and returns stable JSON for storage keys.
func CanonicalDimensionsJSON(dimensions []StoredCloudWatchMetricDimension) (string, error) {
	if len(dimensions) == 0 {
		return "[]", nil
	}
	sorted := append([]StoredCloudWatchMetricDimension(nil), dimensions...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Name != sorted[j].Name {
			return sorted[i].Name < sorted[j].Name
		}
		return sorted[i].Value < sorted[j].Value
	})
	type dim struct {
		Name  string `json:"Name"`
		Value string `json:"Value"`
	}
	out := make([]dim, 0, len(sorted))
	for _, d := range sorted {
		out = append(out, dim{Name: d.Name, Value: d.Value})
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
