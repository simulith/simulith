package cloudwatch

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

type insightsField struct {
	Field string
	Value string
}

type insightsQueryRecord struct {
	Status    string
	Results   [][]insightsField
	Stats     map[string]float64
	CreatedAt time.Time
}

type insightsQueryStore struct {
	mu      sync.RWMutex
	queries map[string]*insightsQueryRecord
}

func newInsightsQueryStore() *insightsQueryStore {
	return &insightsQueryStore{queries: map[string]*insightsQueryRecord{}}
}

func (s *insightsQueryStore) put(id string, rec *insightsQueryRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queries[id] = rec
}

func (s *insightsQueryStore) get(id string) (*insightsQueryRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.queries[id]
	return rec, ok
}

func (s *insightsQueryStore) cancel(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.queries[id]
	if !ok || rec.Status != "Running" {
		return ok
	}
	rec.Status = "Cancelled"
	return true
}

func (s *insightsQueryStore) complete(id string, results [][]insightsField, stats map[string]float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.queries[id]
	if !ok || rec.Status == "Cancelled" {
		return
	}
	rec.Status = "Complete"
	rec.Results = results
	rec.Stats = stats
}

func (h *Handler) ensureInsightsStore() {
	if h.insights == nil {
		h.insights = newInsightsQueryStore()
	}
}

type startQueryRequest struct {
	LogGroupName  string   `json:"logGroupName"`
	LogGroupNames []string `json:"logGroupNames"`
	StartTime     int64    `json:"startTime"`
	EndTime       int64    `json:"endTime"`
	QueryString   string   `json:"queryString"`
	Limit         *int32   `json:"limit"`
}

type getQueryResultsRequest struct {
	QueryID string `json:"queryId"`
}

type stopQueryRequest struct {
	QueryID string `json:"queryId"`
}

type insightsEvent struct {
	groupName     string
	logStreamName string
	timestampMs   int64
	message       string
	parsed        map[string]string
}

type parsedInsightsQuery struct {
	limit            int
	statsCount       bool
	statsCountBy     string
	statsBinField    string
	statsBinDuration time.Duration
	statsBinLabel    string
}

func (h *Handler) startQuery(w http.ResponseWriter, op contracts.Operation, body []byte) {
	h.ensureInsightsStore()
	var req startQueryRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	groups := req.LogGroupNames
	if name := strings.TrimSpace(req.LogGroupName); name != "" {
		groups = append(groups, name)
	}
	if len(groups) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("logGroupName or logGroupNames is required"))
		return
	}
	if strings.TrimSpace(req.QueryString) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("queryString is required"))
		return
	}
	if req.StartTime <= 0 || req.EndTime <= 0 || req.EndTime <= req.StartTime {
		writeServiceError(w, op.Protocol, awserrors.Validation("startTime and endTime are required"))
		return
	}

	queryID, err := newInsightsQueryID()
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to start query"))
		return
	}

	pipeline := parseInsightsPipeline(req.QueryString)
	if req.Limit != nil && *req.Limit > 0 {
		pipeline.limit = int(*req.Limit)
	}
	startMs := req.StartTime * 1000
	endMs := req.EndTime * 1000

	ctx := context.Background()
	for _, groupName := range groups {
		groupName = strings.TrimSpace(groupName)
		if groupName == "" {
			continue
		}
		if _, err := h.Store.GetLogGroup(ctx, groupName); err != nil {
			if errors.Is(err, state.ErrCloudWatchLogGroupNotFound) {
				writeServiceError(w, op.Protocol, awserrors.ServiceFault(
					"ResourceNotFoundException",
					"log group not found",
					http.StatusBadRequest,
					nil,
				))
				return
			}
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to run query"))
			return
		}
	}

	h.insights.put(queryID, &insightsQueryRecord{
		Status:    "Running",
		CreatedAt: time.Now().UTC(),
	})

	go h.runInsightsQuery(queryID, groups, startMs, endMs, pipeline)

	writeJSON(w, op.Protocol, map[string]any{"queryId": queryID})
}

func (h *Handler) runInsightsQuery(
	queryID string,
	groups []string,
	startMs, endMs int64,
	pipeline insightsPipeline,
) {
	time.Sleep(2 * time.Millisecond)
	ctx := context.Background()
	events, scanned, err := h.loadInsightsEvents(ctx, groups, startMs, endMs, pipeline)
	if err != nil {
		h.insights.complete(queryID, nil, map[string]float64{})
		return
	}
	results := executeInsightsPipeline(events, pipeline)
	h.insights.complete(queryID, results, map[string]float64{
		"recordsMatched": float64(len(events)),
		"recordsScanned": float64(scanned),
	})
}

func (h *Handler) loadInsightsEvents(
	ctx context.Context,
	groups []string,
	startMs, endMs int64,
	pipeline insightsPipeline,
) ([]insightsEvent, int, error) {
	var combined []insightsEvent
	scanned := 0
	fetchLimit := pipeline.limit
	if pipeline.needsStatsFetch() || fetchLimit <= 0 {
		fetchLimit = 10000
	}
	filterPattern, filterNegated := pipeline.messagePrefilter()
	for _, groupName := range groups {
		groupName = strings.TrimSpace(groupName)
		if groupName == "" {
			continue
		}
		if _, err := h.Store.GetLogGroup(ctx, groupName); err != nil {
			if errors.Is(err, state.ErrCloudWatchLogGroupNotFound) {
				return nil, 0, err
			}
			return nil, 0, err
		}
		dbFilter := filterPattern
		if filterNegated {
			dbFilter = ""
		}
		rows, err := h.Store.FilterLogEvents(ctx, groupName, state.CloudWatchFilterLogEventsParams{
			Limit:         fetchLimit,
			StartTime:     startMs,
			EndTime:       endMs,
			FilterPattern: dbFilter,
		})
		if err != nil {
			return nil, 0, err
		}
		scanned += len(rows)
		for _, ev := range rows {
			item := insightsEvent{
				groupName:     groupName,
				logStreamName: ev.LogStreamName,
				timestampMs:   ev.TimestampMs,
				message:       ev.Message,
			}
			if filterNegated && filterPattern != "" && strings.Contains(item.message, filterPattern) {
				continue
			}
			combined = append(combined, item)
		}
	}
	return combined, scanned, nil
}

func buildStatsCountResults(events []insightsEvent, parsed parsedInsightsQuery) [][]insightsField {
	counts := map[string]int{}
	if parsed.statsCountBy == "" {
		counts[""] = len(events)
	} else {
		for _, ev := range events {
			key, ok := insightsFieldValue(ev, parsed.statsCountBy)
			if !ok {
				key = ""
			}
			counts[key]++
		}
	}

	type statRow struct {
		key   string
		count int
	}
	rows := make([]statRow, 0, len(counts))
	for key, count := range counts {
		rows = append(rows, statRow{key: key, count: count})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].count != rows[j].count {
			return rows[i].count > rows[j].count
		}
		return rows[i].key < rows[j].key
	})
	if len(rows) > parsed.limit {
		rows = rows[:parsed.limit]
	}

	results := make([][]insightsField, 0, len(rows))
	for _, row := range rows {
		fields := make([]insightsField, 0, 2)
		if parsed.statsCountBy != "" {
			fields = append(fields, insightsField{Field: parsed.statsCountBy, Value: row.key})
		}
		fields = append(fields, insightsField{Field: "count()", Value: strconv.Itoa(row.count)})
		results = append(results, fields)
	}
	return results
}

func buildStatsBinResults(events []insightsEvent, parsed parsedInsightsQuery) [][]insightsField {
	durMs := parsed.statsBinDuration.Milliseconds()
	if durMs <= 0 {
		return buildStatsCountResults(events, parsed)
	}
	counts := map[int64]int{}
	for _, ev := range events {
		ts := ev.timestampMs
		if parsed.statsBinField != "" && parsed.statsBinField != "@timestamp" {
			if value, ok := insightsFieldValue(ev, parsed.statsBinField); ok {
				if binTime, err := time.Parse(time.RFC3339Nano, value); err == nil {
					ts = binTime.UnixMilli()
				}
			}
		}
		binStart := (ts / durMs) * durMs
		counts[binStart]++
	}

	type statRow struct {
		binStart int64
		count    int
	}
	rows := make([]statRow, 0, len(counts))
	for binStart, count := range counts {
		rows = append(rows, statRow{binStart: binStart, count: count})
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].binStart < rows[j].binStart
	})
	if len(rows) > parsed.limit {
		rows = rows[:parsed.limit]
	}

	binField := parsed.statsBinLabel
	if binField == "" {
		binField = "bin(@timestamp, 1m)"
	}
	results := make([][]insightsField, 0, len(rows))
	for _, row := range rows {
		results = append(results, []insightsField{
			{
				Field: binField,
				Value: time.UnixMilli(row.binStart).UTC().Format(time.RFC3339Nano),
			},
			{Field: "count()", Value: strconv.Itoa(row.count)},
		})
	}
	return results
}

func defaultInsightsFields() []string {
	return []string{"@timestamp", "@message", "@logStream"}
}

func insightsFieldValue(ev insightsEvent, field string) (string, bool) {
	switch strings.TrimSpace(field) {
	case "@timestamp":
		return time.UnixMilli(ev.timestampMs).UTC().Format(time.RFC3339Nano), true
	case "@message":
		return ev.message, true
	case "@logStream":
		return ev.logStreamName, true
	case "@logGroup":
		return ev.groupName, true
	default:
		if ev.parsed != nil {
			if value, ok := ev.parsed[field]; ok {
				return value, true
			}
		}
		return "", false
	}
}

func (h *Handler) getQueryResults(w http.ResponseWriter, op contracts.Operation, body []byte) {
	h.ensureInsightsStore()
	var req getQueryResultsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	queryID := strings.TrimSpace(req.QueryID)
	if queryID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("queryId is required"))
		return
	}
	rec, ok := h.insights.get(queryID)
	if !ok {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"ResourceNotFoundException",
			"query not found",
			http.StatusBadRequest,
			nil,
		))
		return
	}

	resultRows := make([][]map[string]any, 0, len(rec.Results))
	for _, row := range rec.Results {
		items := make([]map[string]any, 0, len(row))
		for _, field := range row {
			items = append(items, map[string]any{"field": field.Field, "value": field.Value})
		}
		resultRows = append(resultRows, items)
	}
	writeJSON(w, op.Protocol, map[string]any{
		"queryLanguage": "CWLI",
		"results":       resultRows,
		"statistics":    rec.Stats,
		"status":        rec.Status,
	})
}

func (h *Handler) stopQuery(w http.ResponseWriter, op contracts.Operation, body []byte) {
	h.ensureInsightsStore()
	var req stopQueryRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	queryID := strings.TrimSpace(req.QueryID)
	if queryID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("queryId is required"))
		return
	}
	if !h.insights.cancel(queryID) {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"ResourceNotFoundException",
			"query not found",
			http.StatusBadRequest,
			nil,
		))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func newInsightsQueryID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func parseInsightsBinDuration(n int, unit string) time.Duration {
	switch strings.ToLower(unit) {
	case "h":
		return time.Duration(n) * time.Hour
	case "d":
		return time.Duration(n) * 24 * time.Hour
	default:
		return time.Duration(n) * time.Minute
	}
}

func parseInsightsNamedGroups(pattern string) []string {
	matches := regexp.MustCompile(`\(\?<(\w+)>`).FindAllStringSubmatch(pattern, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) == 2 {
			out = append(out, m[1])
		}
	}
	return out
}

func parseInsightsFieldList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		field := strings.TrimSpace(part)
		if field != "" {
			out = append(out, field)
		}
	}
	return out
}

