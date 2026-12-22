package eventbridge

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

type createEventBusRequest struct {
	Name string `json:"Name"`
}

type namedBusRequest struct {
	Name string `json:"Name"`
}

func (h *Handler) createEventBus(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req createEventBusRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Name is required"))
		return
	}
	if strings.EqualFold(name, defaultBusName) {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"ResourceAlreadyExistsException",
			"Event bus default already exists",
			http.StatusBadRequest,
			nil,
		))
		return
	}

	ctx := context.Background()
	if _, err := h.Store.GetEventBus(ctx, name); err == nil {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"ResourceAlreadyExistsException",
			"Event bus "+name+" already exists",
			http.StatusBadRequest,
			nil,
		))
		return
	} else if !errors.Is(err, state.ErrEventBridgeBusNotFound) {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load event bus"))
		return
	}

	now := time.Now().UTC().Format(time.RFC3339)
	bus := state.StoredEventBridgeBus{
		Name:      name,
		ARN:       h.busARN(name),
		CreatedAt: now,
	}
	if err := h.Store.PutEventBus(ctx, bus); err != nil {
		if errors.Is(err, state.ErrEventBridgeBusExists) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceAlreadyExistsException",
				"Event bus "+name+" already exists",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to create event bus"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{"EventBusArn": bus.ARN})
}

func (h *Handler) deleteEventBus(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req namedBusRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Name is required"))
		return
	}
	if strings.EqualFold(name, defaultBusName) {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"ValidationException",
			"Cannot delete event bus default",
			http.StatusBadRequest,
			nil,
		))
		return
	}

	ctx := context.Background()
	if _, err := h.Store.GetEventBus(ctx, name); err != nil {
		if errors.Is(err, state.ErrEventBridgeBusNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Event bus "+name+" not found",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load event bus"))
		return
	}

	rules, err := h.Store.ListRules(ctx, name)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list rules"))
		return
	}
	if len(rules) > 0 {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"ValidationException",
			"Event bus is not empty",
			http.StatusBadRequest,
			nil,
		))
		return
	}

	ok, err := h.Store.DeleteEventBus(ctx, name)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete event bus"))
		return
	}
	if !ok {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"ResourceNotFoundException",
			"Event bus "+name+" not found",
			http.StatusBadRequest,
			nil,
		))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) describeEventBus(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req namedBusRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = defaultBusName
	}
	bus, err := h.Store.GetEventBus(context.Background(), name)
	if err != nil {
		if errors.Is(err, state.ErrEventBridgeBusNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Event bus "+name+" not found",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load event bus"))
		return
	}
	writeJSON(w, op.Protocol, busResponse(bus))
}

func (h *Handler) listEventBuses(w http.ResponseWriter, op contracts.Operation, _ []byte) {
	buses, err := h.Store.ListEventBuses(context.Background())
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list event buses"))
		return
	}
	out := make([]map[string]any, 0, len(buses))
	for i := range buses {
		out = append(out, busResponse(&buses[i]))
	}
	writeJSON(w, op.Protocol, map[string]any{"EventBuses": out})
}

func busResponse(bus *state.StoredEventBridgeBus) map[string]any {
	out := map[string]any{
		"Name": bus.Name,
		"Arn":  bus.ARN,
	}
	if bus.CreatedAt != "" {
		out["CreationTime"] = eventsTimestamp(bus.CreatedAt)
	}
	return out
}

func (h *Handler) busARN(name string) string {
	return "arn:aws:events:" + h.Region + ":" + h.AccountID + ":event-bus/" + name
}

func (h *Handler) ensureBusExists(ctx context.Context, name string) error {
	_, err := h.Store.GetEventBus(ctx, name)
	return err
}
