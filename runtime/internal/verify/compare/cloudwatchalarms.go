package compare

import (
	"encoding/json"
	"sort"
)

// CloudWatchAlarmsIgnoreKeys are stripped for CloudWatch Alarms parity comparison.
var CloudWatchAlarmsIgnoreKeys = []string{
	"AlarmArn",
	"StateUpdatedTimestamp",
	"StateReason",
}

func sortCloudWatchAlarmsArrays(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	sortCloudWatchAlarmsInValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortCloudWatchAlarmsInValue(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if list, ok := m["MetricAlarms"].([]any); ok {
		sort.Slice(list, func(i, j int) bool {
			ni, _ := list[i].(map[string]any)["AlarmName"].(string)
			nj, _ := list[j].(map[string]any)["AlarmName"].(string)
			return ni < nj
		})
		m["MetricAlarms"] = list
	}
}

// NormalizeCloudWatchAlarms prepares CloudWatch Alarms SDK JSON for parity comparison.
func NormalizeCloudWatchAlarms(data []byte) ([]byte, error) {
	sorted, err := sortCloudWatchAlarmsArrays(data)
	if err != nil {
		return nil, err
	}
	keys := append(append([]string{}, DefaultIgnoreKeys...), CloudWatchAlarmsIgnoreKeys...)
	stripped, err := StripKeys(sorted, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualCloudWatchAlarms compares normalized CloudWatch Alarms JSON blobs.
func EqualCloudWatchAlarms(a, b []byte) (bool, string) {
	ok, diff, _ := EqualCloudWatchAlarmsWithDetail(a, b)
	return ok, diff
}

// EqualCloudWatchAlarmsWithDetail compares normalized CloudWatch Alarms JSON and returns the first field diff.
func EqualCloudWatchAlarmsWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeCloudWatchAlarms(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeCloudWatchAlarms(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
