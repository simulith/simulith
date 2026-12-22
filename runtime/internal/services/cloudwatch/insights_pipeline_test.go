package cloudwatch_test

import (
	"encoding/json"
	"testing"
	"time"
)

func TestCloudWatch_logsInsights_pipelineParseFilterFields(t *testing.T) {
	t.Parallel()
	h := testLogsHandler(t)
	group := "/aws/lambda/demo"
	seedInsightsLogGroup(t, h.Store, group, "stream-a", []string{
		"level=INFO boot ok",
		"level=ERROR request failed",
		"level=ERROR timeout",
	})

	now := time.Now().UTC().UnixMilli()
	startBody, _ := json.Marshal(map[string]any{
		"logGroupName": group,
		"startTime":    now/1000 - 60,
		"endTime":      now/1000 + 60,
		"queryString":  "parse @message /level=(?<level>\\w+)/ | filter level = 'ERROR' | fields @message, level | limit 10",
	})
	queryID := startInsightsQuery(t, h, startBody)
	getResp := getInsightsResults(t, h, queryID)
	if len(getResp.Results) != 2 {
		t.Fatalf("expected 2 ERROR rows, got %+v", getResp.Results)
	}
}

func TestCloudWatch_logsInsights_pipelineDedup(t *testing.T) {
	t.Parallel()
	h := testLogsHandler(t)
	group := "/aws/lambda/demo"
	seedInsightsLogGroup(t, h.Store, group, "stream-a", []string{"dup", "dup", "unique"})

	now := time.Now().UTC().UnixMilli()
	startBody, _ := json.Marshal(map[string]any{
		"logGroupName": group,
		"startTime":    now/1000 - 60,
		"endTime":      now/1000 + 60,
		"queryString":  "fields @message | dedup @message | limit 10",
	})
	queryID := startInsightsQuery(t, h, startBody)
	getResp := getInsightsResults(t, h, queryID)
	if len(getResp.Results) != 2 {
		t.Fatalf("expected 2 deduped rows, got %+v", getResp.Results)
	}
}

func TestCloudWatch_logsInsights_splitStagesRespectsRegexSlashes(t *testing.T) {
	t.Parallel()
	h := testLogsHandler(t)
	group := "/aws/lambda/demo"
	seedInsightsLogGroup(t, h.Store, group, "stream-a", []string{"path=/a/b/c done"})

	now := time.Now().UTC().UnixMilli()
	startBody, _ := json.Marshal(map[string]any{
		"logGroupName": group,
		"startTime":    now/1000 - 60,
		"endTime":      now/1000 + 60,
		"queryString":  "parse @message /path=(?<path>[^ ]+)/ | filter path like '/a/b/*' | fields path | limit 5",
	})
	queryID := startInsightsQuery(t, h, startBody)
	getResp := getInsightsResults(t, h, queryID)
	if len(getResp.Results) != 1 {
		t.Fatalf("expected 1 parsed path row, got %+v", getResp.Results)
	}
}
