package compare

import (
	"encoding/json"
	"sort"
)

// CloudWatchDashboardsIgnoreKeys are stripped for dashboard parity comparison.
var CloudWatchDashboardsIgnoreKeys = []string{
	"DashboardArn",
	"LastModified",
	"Size",
}

func sortCloudWatchDashboardsArrays(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	sortCloudWatchDashboardsInValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortCloudWatchDashboardsInValue(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if list, ok := m["DashboardEntries"].([]any); ok {
		sort.Slice(list, func(i, j int) bool {
			ni, _ := list[i].(map[string]any)["DashboardName"].(string)
			nj, _ := list[j].(map[string]any)["DashboardName"].(string)
			return ni < nj
		})
		m["DashboardEntries"] = list
	}
}

// NormalizeCloudWatchDashboards prepares CloudWatch Dashboards SDK JSON for parity comparison.
func NormalizeCloudWatchDashboards(data []byte) ([]byte, error) {
	sorted, err := sortCloudWatchDashboardsArrays(data)
	if err != nil {
		return nil, err
	}
	keys := append(append([]string{}, DefaultIgnoreKeys...), CloudWatchDashboardsIgnoreKeys...)
	stripped, err := StripKeys(sorted, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualCloudWatchDashboardsWithDetail compares normalized dashboard JSON blobs.
func EqualCloudWatchDashboardsWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeCloudWatchDashboards(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeCloudWatchDashboards(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
