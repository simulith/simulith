package cloudwatch_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/services/cloudwatch"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testLogsHandler(t *testing.T) *cloudwatch.Handler {
	t.Helper()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return cloudwatch.NewHandler(store, "us-east-1", "")
}

func TestCloudWatch_logsInsights_startGetQuery(t *testing.T) {
	t.Parallel()
	h := testLogsHandler(t)
	group := "/aws/lambda/demo"
	stream := "2026/09/17/[$LATEST]abc"
	ctx := t.Context()

	store := h.Store
	if err := store.PutLogGroup(ctx, state.StoredCloudWatchLogGroup{Name: group, ARN: "arn", CreationTime: time.Now().UnixMilli()}); err != nil {
		t.Fatalf("PutLogGroup: %v", err)
	}
	if err := store.PutLogStream(ctx, state.StoredCloudWatchLogStream{
		LogGroupName: group, Name: stream, ARN: "arn", CreationTime: time.Now().UnixMilli(),
	}); err != nil {
		t.Fatalf("PutLogStream: %v", err)
	}
	now := time.Now().UTC().UnixMilli()
	if _, err := store.AppendLogEvents(ctx, group, stream, []state.StoredCloudWatchLogEvent{
		{TimestampMs: now, Message: "error: something failed", IngestionTime: now},
		{TimestampMs: now + 1, Message: "info: ok", IngestionTime: now + 1},
	}, ""); err != nil {
		t.Fatalf("AppendLogEvents: %v", err)
	}

	startBody, _ := json.Marshal(map[string]any{
		"logGroupName": group,
		"startTime":    now/1000 - 60,
		"endTime":      now/1000 + 60,
		"queryString":  "fields @timestamp, @message | filter @message like /error/ | sort @timestamp desc | limit 10",
	})
	startOp := contracts.Operation{Name: "StartQuery", Protocol: contracts.JSONProtocol11}
	startRec := httptest.NewRecorder()
	if !h.ServeOperation(startRec, startOp, startBody) {
		t.Fatal("expected StartQuery handled")
	}
	if startRec.Code != http.StatusOK {
		t.Fatalf("StartQuery status=%d body=%s", startRec.Code, startRec.Body.String())
	}
	var startResp struct {
		QueryID string `json:"queryId"`
	}
	if err := json.Unmarshal(startRec.Body.Bytes(), &startResp); err != nil || startResp.QueryID == "" {
		t.Fatalf("StartQuery response: %s err=%v", startRec.Body.String(), err)
	}

	getResp := getInsightsResults(t, h, startResp.QueryID)
	if len(getResp.Results) != 1 {
		t.Fatalf("unexpected results: %+v", getResp)
	}
}

func TestCloudWatch_logsInsights_fieldsSelection(t *testing.T) {
	t.Parallel()
	h := testLogsHandler(t)
	group := "/aws/lambda/demo"
	stream := "stream-a"
	seedInsightsLogGroup(t, h.Store, group, stream, []string{"alpha line", "beta line"})

	now := time.Now().UTC().UnixMilli()
	startBody, _ := json.Marshal(map[string]any{
		"logGroupName": group,
		"startTime":    now/1000 - 60,
		"endTime":      now/1000 + 60,
		"queryString":  "fields @message | filter @message like /alpha/ | limit 5",
	})
	queryID := startInsightsQuery(t, h, startBody)
	getResp := getInsightsResults(t, h, queryID)
	if len(getResp.Results) != 1 || len(getResp.Results[0]) != 1 {
		t.Fatalf("expected one @message field, got %+v", getResp.Results)
	}
	if getResp.Results[0][0]["field"] != "@message" || getResp.Results[0][0]["value"] != "alpha line" {
		t.Fatalf("unexpected field row: %+v", getResp.Results[0])
	}
}

func TestCloudWatch_logsInsights_statsCountByLogStream(t *testing.T) {
	t.Parallel()
	h := testLogsHandler(t)
	group := "/aws/lambda/demo"
	store := h.Store
	seedInsightsLogGroup(t, store, group, "stream-a", []string{"one", "two"})
	seedInsightsStream(t, store, group, "stream-b", []string{"three"})

	now := time.Now().UTC().UnixMilli()
	startBody, _ := json.Marshal(map[string]any{
		"logGroupName": group,
		"startTime":    now/1000 - 60,
		"endTime":      now/1000 + 60,
		"queryString":  "stats count() by @logStream | limit 10",
	})
	queryID := startInsightsQuery(t, h, startBody)
	getResp := getInsightsResults(t, h, queryID)
	if len(getResp.Results) != 2 {
		t.Fatalf("expected 2 stream buckets, got %+v", getResp.Results)
	}
}

func TestCloudWatch_logsInsights_parseNamedCapture(t *testing.T) {
	t.Parallel()
	h := testLogsHandler(t)
	group := "/aws/lambda/demo"
	seedInsightsLogGroup(t, h.Store, group, "stream-a", []string{"status=OK request done", "status=ERR request failed"})

	now := time.Now().UTC().UnixMilli()
	startBody, _ := json.Marshal(map[string]any{
		"logGroupName": group,
		"startTime":    now/1000 - 60,
		"endTime":      now/1000 + 60,
		"queryString":  "fields @message, status | parse @message /status=(?<status>\\w+)/ | limit 10",
	})
	queryID := startInsightsQuery(t, h, startBody)
	getResp := getInsightsResults(t, h, queryID)
	if len(getResp.Results) != 2 {
		t.Fatalf("expected 2 rows after parse, got %+v", getResp.Results)
	}
	statusValues := map[string]bool{}
	for _, row := range getResp.Results {
		for _, field := range row {
			if field["field"] == "status" {
				statusValues[field["value"]] = true
			}
		}
	}
	if !statusValues["OK"] || !statusValues["ERR"] {
		t.Fatalf("expected parsed status OK and ERR, got %+v", getResp.Results)
	}
}

func TestCloudWatch_logsInsights_filterNotLike(t *testing.T) {
	t.Parallel()
	h := testLogsHandler(t)
	group := "/aws/lambda/demo"
	seedInsightsLogGroup(t, h.Store, group, "stream-a", []string{"keep me", "drop noise"})

	now := time.Now().UTC().UnixMilli()
	startBody, _ := json.Marshal(map[string]any{
		"logGroupName": group,
		"startTime":    now/1000 - 60,
		"endTime":      now/1000 + 60,
		"queryString":  "fields @message | filter @message not like /noise/ | limit 10",
	})
	queryID := startInsightsQuery(t, h, startBody)
	getResp := getInsightsResults(t, h, queryID)
	if len(getResp.Results) != 1 {
		t.Fatalf("expected 1 row after not like, got %+v", getResp.Results)
	}
	if getResp.Results[0][0]["value"] != "keep me" {
		t.Fatalf("unexpected message: %+v", getResp.Results[0])
	}
}

func seedInsightsLogGroup(t *testing.T, store state.CloudWatchLogsStore, group, stream string, messages []string) {
	t.Helper()
	ctx := t.Context()
	if err := store.PutLogGroup(ctx, state.StoredCloudWatchLogGroup{Name: group, ARN: "arn", CreationTime: time.Now().UnixMilli()}); err != nil {
		t.Fatalf("PutLogGroup: %v", err)
	}
	seedInsightsStream(t, store, group, stream, messages)
}

func seedInsightsStream(t *testing.T, store state.CloudWatchLogsStore, group, stream string, messages []string) {
	t.Helper()
	ctx := t.Context()
	if err := store.PutLogStream(ctx, state.StoredCloudWatchLogStream{
		LogGroupName: group, Name: stream, ARN: "arn", CreationTime: time.Now().UnixMilli(),
	}); err != nil {
		t.Fatalf("PutLogStream: %v", err)
	}
	now := time.Now().UTC().UnixMilli()
	events := make([]state.StoredCloudWatchLogEvent, 0, len(messages))
	for i, msg := range messages {
		ts := now + int64(i)
		events = append(events, state.StoredCloudWatchLogEvent{TimestampMs: ts, Message: msg, IngestionTime: ts})
	}
	if _, err := store.AppendLogEvents(ctx, group, stream, events, ""); err != nil {
		t.Fatalf("AppendLogEvents: %v", err)
	}
}

func startInsightsQuery(t *testing.T, h *cloudwatch.Handler, startBody []byte) string {
	t.Helper()
	startOp := contracts.Operation{Name: "StartQuery", Protocol: contracts.JSONProtocol11}
	startRec := httptest.NewRecorder()
	if !h.ServeOperation(startRec, startOp, startBody) {
		t.Fatal("expected StartQuery handled")
	}
	var startResp struct {
		QueryID string `json:"queryId"`
	}
	if err := json.Unmarshal(startRec.Body.Bytes(), &startResp); err != nil || startResp.QueryID == "" {
		t.Fatalf("StartQuery response: %s err=%v", startRec.Body.String(), err)
	}
	return startResp.QueryID
}

type insightsTestResults struct {
	Status  string
	Results [][]map[string]string
}

func getInsightsResults(t *testing.T, h *cloudwatch.Handler, queryID string) insightsTestResults {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	getOp := contracts.Operation{Name: "GetQueryResults", Protocol: contracts.JSONProtocol11}
	for {
		getBody, _ := json.Marshal(map[string]any{"queryId": queryID})
		getRec := httptest.NewRecorder()
		if !h.ServeOperation(getRec, getOp, getBody) {
			t.Fatal("expected GetQueryResults handled")
		}
		var getResp struct {
			Status  string                `json:"status"`
			Results [][]map[string]string `json:"results"`
		}
		if err := json.Unmarshal(getRec.Body.Bytes(), &getResp); err != nil {
			t.Fatalf("parse GetQueryResults: %v", err)
		}
		if getResp.Status == "Complete" {
			return insightsTestResults{Status: getResp.Status, Results: getResp.Results}
		}
		if getResp.Status == "Running" && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		t.Fatalf("expected Complete, got %s", getResp.Status)
	}
}

func TestCloudWatch_logsInsights_asyncRunning(t *testing.T) {
	t.Parallel()
	h := testLogsHandler(t)
	group := "/aws/lambda/demo"
	seedInsightsLogGroup(t, h.Store, group, "stream-a", []string{"async line"})

	now := time.Now().UTC().UnixMilli()
	startBody, _ := json.Marshal(map[string]any{
		"logGroupName": group,
		"startTime":    now/1000 - 60,
		"endTime":      now/1000 + 60,
		"queryString":  "fields @message | limit 5",
	})
	queryID := startInsightsQuery(t, h, startBody)

	getBody, _ := json.Marshal(map[string]any{"queryId": queryID})
	getOp := contracts.Operation{Name: "GetQueryResults", Protocol: contracts.JSONProtocol11}
	deadline := time.Now().Add(2 * time.Second)
	sawRunning := false
	for time.Now().Before(deadline) {
		getRec := httptest.NewRecorder()
		if !h.ServeOperation(getRec, getOp, getBody) {
			t.Fatal("expected GetQueryResults handled")
		}
		var getResp struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(getRec.Body.Bytes(), &getResp); err != nil {
			t.Fatalf("parse GetQueryResults: %v", err)
		}
		if getResp.Status == "Running" {
			sawRunning = true
		}
		if getResp.Status == "Complete" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !sawRunning {
		t.Fatal("expected Running status before Complete for async query")
	}
}

func TestCloudWatch_logsInsights_statsBinByTimestamp(t *testing.T) {
	t.Parallel()
	h := testLogsHandler(t)
	group := "/aws/lambda/demo"
	ctx := t.Context()
	if err := h.Store.PutLogGroup(ctx, state.StoredCloudWatchLogGroup{Name: group, ARN: "arn", CreationTime: time.Now().UnixMilli()}); err != nil {
		t.Fatalf("PutLogGroup: %v", err)
	}
	if err := h.Store.PutLogStream(ctx, state.StoredCloudWatchLogStream{
		LogGroupName: group, Name: "stream-a", ARN: "arn", CreationTime: time.Now().UnixMilli(),
	}); err != nil {
		t.Fatalf("PutLogStream: %v", err)
	}
	base := time.Date(2026, 9, 22, 10, 0, 0, 0, time.UTC)
	events := []state.StoredCloudWatchLogEvent{
		{TimestampMs: base.UnixMilli(), Message: "a", IngestionTime: base.UnixMilli()},
		{TimestampMs: base.Add(2 * time.Minute).UnixMilli(), Message: "b", IngestionTime: base.Add(2 * time.Minute).UnixMilli()},
		{TimestampMs: base.Add(4 * time.Minute).UnixMilli(), Message: "c", IngestionTime: base.Add(4 * time.Minute).UnixMilli()},
	}
	if _, err := h.Store.AppendLogEvents(ctx, group, "stream-a", events, ""); err != nil {
		t.Fatalf("AppendLogEvents: %v", err)
	}

	startBody, _ := json.Marshal(map[string]any{
		"logGroupName": group,
		"startTime":    base.Unix() - 60,
		"endTime":      base.Add(10 * time.Minute).Unix(),
		"queryString":  "stats count() by bin(@timestamp, 2m) | limit 10",
	})
	queryID := startInsightsQuery(t, h, startBody)
	getResp := getInsightsResults(t, h, queryID)
	if len(getResp.Results) != 3 {
		t.Fatalf("expected 3 time bins, got %+v", getResp.Results)
	}
}
