package compare

import (
	"encoding/json"
	"sort"
)

// CloudWatchMetricsIgnoreKeys are stripped for CloudWatch Metrics parity comparison.
var CloudWatchMetricsIgnoreKeys = []string{
	"Label",
	"Timestamp",
}

func sortCloudWatchMetricsArrays(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	sortCloudWatchMetricsInValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortCloudWatchMetricsInValue(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if list, ok := m["Metrics"].([]any); ok {
		sort.Slice(list, func(i, j int) bool {
			ni, _ := list[i].(map[string]any)["MetricName"].(string)
			nj, _ := list[j].(map[string]any)["MetricName"].(string)
			return ni < nj
		})
		m["Metrics"] = list
	}
	if list, ok := m["Datapoints"].([]any); ok {
		sort.Slice(list, func(i, j int) bool {
			ai, _ := list[i].(map[string]any)["Average"].(float64)
			aj, _ := list[j].(map[string]any)["Average"].(float64)
			return ai < aj
		})
		m["Datapoints"] = list
	}
}

// NormalizeCloudWatchMetrics prepares CloudWatch Metrics SDK JSON for parity comparison.
func NormalizeCloudWatchMetrics(data []byte) ([]byte, error) {
	sorted, err := sortCloudWatchMetricsArrays(data)
	if err != nil {
		return nil, err
	}
	keys := append(append([]string{}, DefaultIgnoreKeys...), CloudWatchMetricsIgnoreKeys...)
	stripped, err := StripKeys(sorted, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualCloudWatchMetrics compares normalized CloudWatch Metrics JSON blobs.
func EqualCloudWatchMetrics(a, b []byte) (bool, string) {
	ok, diff, _ := EqualCloudWatchMetricsWithDetail(a, b)
	return ok, diff
}

// EqualCloudWatchMetricsWithDetail compares normalized CloudWatch Metrics JSON and returns the first field diff.
func EqualCloudWatchMetricsWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeCloudWatchMetrics(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeCloudWatchMetrics(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
