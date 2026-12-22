package cloudwatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

// ServeOperation routes Logs_20140328.* operations.
func (h *Handler) ServeOperation(w http.ResponseWriter, op contracts.Operation, body []byte) bool {
	switch op.Name {
	case "CreateLogGroup":
		h.createLogGroup(w, op, body)
	case "DeleteLogGroup":
		h.deleteLogGroup(w, op, body)
	case "DescribeLogGroups":
		h.describeLogGroups(w, op, body)
	case "CreateLogStream":
		h.createLogStream(w, op, body)
	case "DeleteLogStream":
		h.deleteLogStream(w, op, body)
	case "DescribeLogStreams":
		h.describeLogStreams(w, op, body)
	case "PutLogEvents":
		h.putLogEvents(w, op, body)
	case "GetLogEvents":
		h.getLogEvents(w, op, body)
	case "FilterLogEvents":
		h.filterLogEvents(w, op, body)
	case "StartQuery":
		h.startQuery(w, op, body)
	case "GetQueryResults":
		h.getQueryResults(w, op, body)
	case "StopQuery":
		h.stopQuery(w, op, body)
	default:
		writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported operation: "+op.Name))
	}
	return true
}

type createLogGroupRequest struct {
	LogGroupName    string `json:"logGroupName"`
	RetentionInDays *int   `json:"retentionInDays"`
}

type namedLogGroupRequest struct {
	LogGroupName string `json:"logGroupName"`
}

type describeLogGroupsRequest struct {
	LogGroupNamePrefix string `json:"logGroupNamePrefix"`
	Limit              *int   `json:"limit"`
}

type createLogStreamRequest struct {
	LogGroupName  string `json:"logGroupName"`
	LogStreamName string `json:"logStreamName"`
}

type describeLogStreamsRequest struct {
	LogGroupName        string `json:"logGroupName"`
	LogStreamNamePrefix string `json:"logStreamNamePrefix"`
	Limit               *int   `json:"limit"`
	OrderBy             string `json:"orderBy"`
	Descending          *bool  `json:"descending"`
}

type putLogEventsRequest struct {
	LogGroupName  string          `json:"logGroupName"`
	LogStreamName string          `json:"logStreamName"`
	LogEvents     []logEventInput `json:"logEvents"`
	SequenceToken *string         `json:"sequenceToken"`
}

type logEventInput struct {
	Timestamp int64  `json:"timestamp"`
	Message   string `json:"message"`
}

func (h *Handler) createLogGroup(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req createLogGroupRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.LogGroupName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("logGroupName is required"))
		return
	}
	now := time.Now().UTC().UnixMilli()
	group := state.StoredCloudWatchLogGroup{
		Name:            name,
		ARN:             h.logGroupARN(name),
		RetentionInDays: req.RetentionInDays,
		CreationTime:    now,
	}
	if err := h.Store.PutLogGroup(context.Background(), group); err != nil {
		if errors.Is(err, state.ErrCloudWatchLogGroupExists) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceAlreadyExistsException",
				"log group already exists",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to create log group"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) deleteLogGroup(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req namedLogGroupRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.LogGroupName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("logGroupName is required"))
		return
	}
	ok, err := h.Store.DeleteLogGroup(context.Background(), name)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete log group"))
		return
	}
	if !ok {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"ResourceNotFoundException",
			"log group not found",
			http.StatusBadRequest,
			nil,
		))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) describeLogGroups(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req describeLogGroupsRequest
	if body != nil {
		_ = json.Unmarshal(body, &req)
	}
	limit := 0
	if req.Limit != nil && *req.Limit > 0 {
		limit = *req.Limit
	}
	groups, err := h.Store.ListLogGroups(context.Background(), strings.TrimSpace(req.LogGroupNamePrefix), limit)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list log groups"))
		return
	}
	out := make([]map[string]any, 0, len(groups))
	for i := range groups {
		out = append(out, logGroupResponse(&groups[i]))
	}
	writeJSON(w, op.Protocol, map[string]any{"logGroups": out})
}

func (h *Handler) createLogStream(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req createLogStreamRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	groupName := strings.TrimSpace(req.LogGroupName)
	streamName := strings.TrimSpace(req.LogStreamName)
	if groupName == "" || streamName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("logGroupName and logStreamName are required"))
		return
	}
	ctx := context.Background()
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
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load log group"))
		return
	}
	now := time.Now().UTC().UnixMilli()
	stream := state.StoredCloudWatchLogStream{
		LogGroupName: groupName,
		Name:         streamName,
		ARN:          h.logStreamARN(groupName, streamName),
		CreationTime: now,
	}
	if err := h.Store.PutLogStream(ctx, stream); err != nil {
		if errors.Is(err, state.ErrCloudWatchLogStreamExists) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceAlreadyExistsException",
				"log stream already exists",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to create log stream"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) deleteLogStream(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req createLogStreamRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	groupName := strings.TrimSpace(req.LogGroupName)
	streamName := strings.TrimSpace(req.LogStreamName)
	if groupName == "" || streamName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("logGroupName and logStreamName are required"))
		return
	}
	ctx := context.Background()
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
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load log group"))
		return
	}
	ok, err := h.Store.DeleteLogStream(ctx, groupName, streamName)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete log stream"))
		return
	}
	if !ok {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"ResourceNotFoundException",
			"log stream not found",
			http.StatusBadRequest,
			nil,
		))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) describeLogStreams(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req describeLogStreamsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	groupName := strings.TrimSpace(req.LogGroupName)
	if groupName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("logGroupName is required"))
		return
	}
	limit := 0
	if req.Limit != nil && *req.Limit > 0 {
		limit = *req.Limit
	}
	streams, err := h.Store.ListLogStreams(context.Background(), groupName, strings.TrimSpace(req.LogStreamNamePrefix), limit)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list log streams"))
		return
	}
	out := make([]map[string]any, 0, len(streams))
	for i := range streams {
		out = append(out, logStreamResponse(&streams[i]))
	}
	writeJSON(w, op.Protocol, map[string]any{"logStreams": out})
}

func (h *Handler) putLogEvents(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req putLogEventsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	groupName := strings.TrimSpace(req.LogGroupName)
	streamName := strings.TrimSpace(req.LogStreamName)
	if groupName == "" || streamName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("logGroupName and logStreamName are required"))
		return
	}
	if len(req.LogEvents) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("logEvents must not be empty"))
		return
	}
	now := time.Now().UTC().UnixMilli()
	events := make([]state.StoredCloudWatchLogEvent, 0, len(req.LogEvents))
	for _, ev := range req.LogEvents {
		ts := ev.Timestamp
		if ts <= 0 {
			ts = now
		}
		events = append(events, state.StoredCloudWatchLogEvent{
			TimestampMs:   ts,
			Message:       ev.Message,
			IngestionTime: now,
		})
	}
	expectedToken := ""
	if req.SequenceToken != nil {
		expectedToken = strings.TrimSpace(*req.SequenceToken)
	}
	nextToken, err := h.Store.AppendLogEvents(context.Background(), groupName, streamName, events, expectedToken)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrCloudWatchLogStreamNotFound):
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"log stream not found",
				http.StatusBadRequest,
				nil,
			))
		case errors.Is(err, state.ErrCloudWatchInvalidSequenceToken):
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"InvalidSequenceTokenException",
				"sequence token is invalid",
				http.StatusBadRequest,
				nil,
			))
		default:
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to put log events"))
		}
		return
	}
	writeJSON(w, op.Protocol, map[string]any{"nextSequenceToken": nextToken})
}

type getLogEventsRequest struct {
	LogGroupName  string  `json:"logGroupName"`
	LogStreamName string  `json:"logStreamName"`
	StartTime     *int64  `json:"startTime"`
	EndTime       *int64  `json:"endTime"`
	Limit         *int    `json:"limit"`
	StartFromHead *bool   `json:"startFromHead"`
	NextToken     *string `json:"nextToken"`
}

func (h *Handler) getLogEvents(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req getLogEventsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	groupName := strings.TrimSpace(req.LogGroupName)
	streamName := strings.TrimSpace(req.LogStreamName)
	if groupName == "" || streamName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("logGroupName and logStreamName are required"))
		return
	}
	if req.NextToken != nil && strings.TrimSpace(*req.NextToken) != "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("nextToken is not supported"))
		return
	}
	ctx := context.Background()
	if _, err := h.Store.GetLogStream(ctx, groupName, streamName); err != nil {
		if errors.Is(err, state.ErrCloudWatchLogStreamNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"log stream not found",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load log stream"))
		return
	}
	params := state.CloudWatchGetLogEventsParams{}
	if req.Limit != nil && *req.Limit > 0 {
		params.Limit = *req.Limit
	}
	if req.StartTime != nil {
		params.StartTime = *req.StartTime
	}
	if req.EndTime != nil {
		params.EndTime = *req.EndTime
	}
	if req.StartFromHead != nil {
		params.StartFromHead = *req.StartFromHead
	}
	events, err := h.Store.GetLogEvents(ctx, groupName, streamName, params)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to get log events"))
		return
	}
	outEvents := make([]map[string]any, 0, len(events))
	for i := range events {
		ev := events[i]
		item := map[string]any{
			"timestamp": ev.TimestampMs,
			"message":   ev.Message,
		}
		if ev.IngestionTime > 0 {
			item["ingestionTime"] = ev.IngestionTime
		}
		outEvents = append(outEvents, item)
	}
	writeJSON(w, op.Protocol, map[string]any{"events": outEvents})
}

type filterLogEventsRequest struct {
	LogGroupName        string   `json:"logGroupName"`
	StartTime           *int64   `json:"startTime"`
	EndTime             *int64   `json:"endTime"`
	Limit               *int     `json:"limit"`
	FilterPattern       *string  `json:"filterPattern"`
	LogStreamNames      []string `json:"logStreamNames"`
	LogStreamNamePrefix *string  `json:"logStreamNamePrefix"`
	NextToken           *string  `json:"nextToken"`
	Interleaved         *bool    `json:"interleaved"`
}

func (h *Handler) filterLogEvents(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req filterLogEventsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	groupName := strings.TrimSpace(req.LogGroupName)
	if groupName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("logGroupName is required"))
		return
	}
	if req.NextToken != nil && strings.TrimSpace(*req.NextToken) != "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("nextToken is not supported"))
		return
	}
	ctx := context.Background()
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
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load log group"))
		return
	}
	params := state.CloudWatchFilterLogEventsParams{}
	if req.Limit != nil && *req.Limit > 0 {
		params.Limit = *req.Limit
	}
	if req.StartTime != nil {
		params.StartTime = *req.StartTime
	}
	if req.EndTime != nil {
		params.EndTime = *req.EndTime
	}
	if req.FilterPattern != nil {
		params.FilterPattern = strings.TrimSpace(*req.FilterPattern)
	}
	if len(req.LogStreamNames) > 0 {
		params.LogStreamNames = append([]string(nil), req.LogStreamNames...)
	}
	if req.LogStreamNamePrefix != nil {
		params.LogStreamNamePrefix = strings.TrimSpace(*req.LogStreamNamePrefix)
	}
	events, err := h.Store.FilterLogEvents(ctx, groupName, params)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to filter log events"))
		return
	}
	searched := make(map[string]struct{})
	outEvents := make([]map[string]any, 0, len(events))
	for i := range events {
		ev := events[i]
		searched[ev.LogStreamName] = struct{}{}
		item := map[string]any{
			"logStreamName": ev.LogStreamName,
			"timestamp":     ev.TimestampMs,
			"message":       ev.Message,
			"eventId":       fmt.Sprintf("%016x", ev.TimestampMs),
		}
		if ev.IngestionTime > 0 {
			item["ingestionTime"] = ev.IngestionTime
		}
		outEvents = append(outEvents, item)
	}
	searchedStreams := make([]map[string]any, 0, len(searched))
	for name := range searched {
		searchedStreams = append(searchedStreams, map[string]any{
			"logStreamName":      name,
			"searchedCompletely": true,
		})
	}
	writeJSON(w, op.Protocol, map[string]any{
		"events":             outEvents,
		"searchedLogStreams": searchedStreams,
	})
}

func logGroupResponse(group *state.StoredCloudWatchLogGroup) map[string]any {
	out := map[string]any{
		"logGroupName":      group.Name,
		"arn":               group.ARN,
		"creationTime":      group.CreationTime,
		"storedBytes":       0,
		"logGroupClass":     "STANDARD",
		"metricFilterCount": 0,
	}
	if group.RetentionInDays != nil {
		out["retentionInDays"] = *group.RetentionInDays
	}
	return out
}

func logStreamResponse(stream *state.StoredCloudWatchLogStream) map[string]any {
	out := map[string]any{
		"logStreamName": stream.Name,
		"arn":           stream.ARN,
		"creationTime":  stream.CreationTime,
		"storedBytes":   0,
	}
	if stream.FirstEventTimestamp > 0 {
		out["firstEventTimestamp"] = stream.FirstEventTimestamp
	}
	if stream.LastEventTimestamp > 0 {
		out["lastEventTimestamp"] = stream.LastEventTimestamp
	}
	if stream.LastIngestionTime > 0 {
		out["lastIngestionTime"] = stream.LastIngestionTime
	}
	if stream.UploadSequenceToken != "" {
		out["uploadSequenceToken"] = stream.UploadSequenceToken
	}
	return out
}

func writeJSON(w http.ResponseWriter, protocol contracts.JSONProtocol, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", protocol.MediaType())
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func writeServiceError(w http.ResponseWriter, protocol contracts.JSONProtocol, fault awserrors.Fault) {
	awserrors.Write(w, protocol, serviceNS, fault)
}
