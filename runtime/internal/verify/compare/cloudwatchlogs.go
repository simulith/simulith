package compare

import (
	"encoding/json"
	"sort"
)

// CloudWatchLogsIgnoreKeys are stripped for CloudWatch Logs parity comparison.
var CloudWatchLogsIgnoreKeys = []string{
	"arn", "Arn",
	"logGroupArn", "LogGroupArn",
	"logStreamArn", "LogStreamArn",
	"creationTime", "CreationTime",
	"storedBytes", "StoredBytes",
	"lastIngestionTime", "LastIngestionTime",
	"ingestionTime", "IngestionTime",
	"firstEventTimestamp", "FirstEventTimestamp",
	"lastEventTimestamp", "LastEventTimestamp",
	"uploadSequenceToken", "UploadSequenceToken",
	"nextSequenceToken", "NextSequenceToken",
	"nextForwardToken", "NextForwardToken",
	"nextBackwardToken", "NextBackwardToken",
	"eventId", "EventId",
	"searchedLogStreams", "SearchedLogStreams",
	"nextToken", "NextToken",
	"bearerTokenAuthenticationEnabled", "BearerTokenAuthenticationEnabled",
}

func sortCloudWatchLogsArrays(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	sortCloudWatchLogsInValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortCloudWatchLogsInValue(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	sortNamedList(m, "logGroups", "LogGroups", "logGroupName", "LogGroupName")
	sortNamedList(m, "logStreams", "LogStreams", "logStreamName", "LogStreamName")
	if list := firstList(m, "events", "Events"); list != nil {
		sort.Slice(list, func(i, j int) bool {
			a, _ := list[i].(map[string]any)
			b, _ := list[j].(map[string]any)
			ta := numberField(a, "timestamp", "Timestamp")
			tb := numberField(b, "timestamp", "Timestamp")
			if ta != tb {
				return ta < tb
			}
			return cwlStringField(a, "message", "Message") < cwlStringField(b, "message", "Message")
		})
	}
}

func sortNamedList(m map[string]any, camel, pascal, nameCamel, namePascal string) {
	list := firstList(m, camel, pascal)
	if list == nil {
		return
	}
	sort.Slice(list, func(i, j int) bool {
		a, _ := list[i].(map[string]any)
		b, _ := list[j].(map[string]any)
		return cwlStringField(a, nameCamel, namePascal) < cwlStringField(b, nameCamel, namePascal)
	})
}

func firstList(m map[string]any, keys ...string) []any {
	for _, k := range keys {
		if list, ok := m[k].([]any); ok {
			return list
		}
	}
	return nil
}

func cwlStringField(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, k := range keys {
		if s, ok := m[k].(string); ok {
			return s
		}
	}
	return ""
}

func numberField(m map[string]any, keys ...string) float64 {
	if m == nil {
		return 0
	}
	for _, k := range keys {
		switch n := m[k].(type) {
		case float64:
			return n
		case int64:
			return float64(n)
		}
	}
	return 0
}

// NormalizeCloudWatchLogs prepares CloudWatch Logs SDK JSON for parity comparison.
func NormalizeCloudWatchLogs(data []byte) ([]byte, error) {
	sorted, err := sortCloudWatchLogsArrays(data)
	if err != nil {
		return nil, err
	}
	keys := append(append([]string{}, DefaultIgnoreKeys...), CloudWatchLogsIgnoreKeys...)
	stripped, err := StripKeys(sorted, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualCloudWatchLogs compares normalized CloudWatch Logs JSON blobs.
func EqualCloudWatchLogs(a, b []byte) (bool, string) {
	ok, diff, _ := EqualCloudWatchLogsWithDetail(a, b)
	return ok, diff
}

// EqualCloudWatchLogsWithDetail compares normalized CloudWatch Logs JSON and returns the first field diff.
func EqualCloudWatchLogsWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeCloudWatchLogs(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeCloudWatchLogs(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
