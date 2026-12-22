package lambda

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

type createESMRequest struct {
	EventSourceArn string `json:"EventSourceArn"`
	FunctionName   string `json:"FunctionName"`
	Enabled        *bool  `json:"Enabled"`
	BatchSize      int    `json:"BatchSize"`
}

type esmConfiguration struct {
	UUID           string  `json:"UUID"`
	State          string  `json:"State"`
	BatchSize      int     `json:"BatchSize"`
	EventSourceArn string  `json:"EventSourceArn"`
	FunctionArn    string  `json:"FunctionArn"`
	LastModified   float64 `json:"LastModified"`
}

func toESMConfiguration(m state.EventSourceMapping, functionArn string) esmConfiguration {
	return esmConfiguration{
		UUID:           m.UUID,
		State:          m.State,
		BatchSize:      m.BatchSize,
		EventSourceArn: m.EventSourceArn,
		FunctionArn:    functionArn,
		LastModified:   float64(m.LastModified.UnixMilli()),
	}
}

func parseSQSQueueName(arn string) (string, error) {
	if !strings.HasPrefix(arn, "arn:aws:sqs:") {
		return "", fmt.Errorf("EventSourceArn must be an SQS queue ARN")
	}
	parts := strings.Split(arn, ":")
	if len(parts) < 6 {
		return "", fmt.Errorf("invalid SQS ARN")
	}
	return parts[len(parts)-1], nil
}

func (h *Handler) createEventSourceMapping(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "failed to read request body")
		return
	}
	var req createESMRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "invalid JSON")
		return
	}
	if req.EventSourceArn == "" || req.FunctionName == "" {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "EventSourceArn and FunctionName are required")
		return
	}

	kind, err := classifyEventSourceARN(req.EventSourceArn)
	if err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", err.Error())
		return
	}

	switch kind {
	case eventSourceSQS:
		if err := h.validateSQSEventSource(r, req.EventSourceArn); err != nil {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", err.Error())
			return
		}
	case eventSourceDynamoDBStream:
		if err := h.validateDynamoDBStreamEventSource(r, req.EventSourceArn); err != nil {
			if errors.Is(err, state.ErrStreamNotFound) {
				writeError(w, http.StatusBadRequest, "InvalidParameterValueException",
					fmt.Sprintf("DynamoDB stream %q does not exist", req.EventSourceArn))
				return
			}
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", err.Error())
			return
		}
	default:
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "unsupported EventSourceArn")
		return
	}

	functionName := parseFunctionName(req.FunctionName)

	if _, err := h.Store.GetFunction(r.Context(), functionName); err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function not found: %s", h.functionArn(functionName)))
			return
		}
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to load function")
		return
	}

	batchSize := normalizeESMBatchSize(kind, req.BatchSize)

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	stateStr := "Enabled"
	if !enabled {
		stateStr = "Disabled"
	}

	m := state.EventSourceMapping{
		UUID:           newRevisionID(),
		FunctionName:   functionName,
		EventSourceArn: req.EventSourceArn,
		BatchSize:      batchSize,
		Enabled:        enabled,
		State:          stateStr,
		LastModified:   time.Now().UTC(),
	}

	if err := h.Store.CreateEventSourceMapping(r.Context(), m); err != nil {
		h.Logger.Error("lambda createESM: store failed", "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to create event source mapping")
		return
	}

	writeJSON(w, http.StatusCreated, toESMConfiguration(m, h.functionArn(functionName)))
}

func normalizeESMBatchSize(kind eventSourceKind, batchSize int) int {
	switch kind {
	case eventSourceDynamoDBStream:
		if batchSize <= 0 {
			return 100
		}
		if batchSize > 1000 {
			return 1000
		}
		return batchSize
	default:
		if batchSize <= 0 {
			return 10
		}
		if batchSize > 10 {
			return 10
		}
		return batchSize
	}
}

func (h *Handler) validateSQSEventSource(r *http.Request, arn string) error {
	queueName, err := parseSQSQueueName(arn)
	if err != nil {
		return err
	}
	if h.SQS == nil {
		return fmt.Errorf("SQS store not configured")
	}
	exists, err := h.SQS.QueueExists(r.Context(), queueName)
	if err != nil {
		h.Logger.Error("lambda createESM: queue check failed", "queue", queueName, "error", err)
		return fmt.Errorf("failed to validate queue")
	}
	if !exists {
		return fmt.Errorf("SQS queue %q does not exist", queueName)
	}
	return nil
}

func (h *Handler) validateDynamoDBStreamEventSource(r *http.Request, arn string) error {
	if h.DynamoDB == nil {
		return fmt.Errorf("DynamoDB store not configured")
	}
	_, err := h.DynamoDB.GetDynamoDBStream(r.Context(), arn)
	return err
}

func (h *Handler) listEventSourceMappings(w http.ResponseWriter, r *http.Request) {
	functionName := r.URL.Query().Get("FunctionName")
	mappings, err := h.Store.ListEventSourceMappings(r.Context(), functionName)
	if err != nil {
		h.Logger.Error("lambda listESM: store failed", "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to list event source mappings")
		return
	}

	cfg := make([]esmConfiguration, 0, len(mappings))
	for _, m := range mappings {
		cfg = append(cfg, toESMConfiguration(m, h.functionArn(m.FunctionName)))
	}
	writeJSON(w, http.StatusOK, map[string]any{"EventSourceMappings": cfg})
}

func (h *Handler) getEventSourceMapping(w http.ResponseWriter, r *http.Request, uuid string) {
	m, err := h.Store.GetEventSourceMapping(r.Context(), uuid)
	if err != nil {
		if errors.Is(err, state.ErrESMNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Event source mapping %s not found", uuid))
			return
		}
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to get event source mapping")
		return
	}
	writeJSON(w, http.StatusOK, toESMConfiguration(m, h.functionArn(m.FunctionName)))
}

func (h *Handler) deleteEventSourceMapping(w http.ResponseWriter, r *http.Request, uuid string) {
	m, err := h.Store.GetEventSourceMapping(r.Context(), uuid)
	if err != nil {
		if errors.Is(err, state.ErrESMNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Event source mapping %s not found", uuid))
			return
		}
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to get event source mapping")
		return
	}
	if err := h.Store.DeleteEventSourceMapping(r.Context(), uuid); err != nil {
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to delete event source mapping")
		return
	}
	writeJSON(w, http.StatusAccepted, toESMConfiguration(m, h.functionArn(m.FunctionName)))
}
