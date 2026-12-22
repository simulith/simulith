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

type startReplayRequest struct {
	ReplayName     string  `json:"ReplayName"`
	Description    string  `json:"Description"`
	EventSourceArn string  `json:"EventSourceArn"`
	EventStartTime float64 `json:"EventStartTime"`
	EventEndTime   float64 `json:"EventEndTime"`
	Destination    *struct {
		Arn string `json:"Arn"`
	} `json:"Destination"`
}

type namedReplayRequest struct {
	ReplayName string `json:"ReplayName"`
}

type listReplaysRequest struct {
	EventSourceArn string `json:"EventSourceArn"`
}

func (h *Handler) startReplay(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req startReplayRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	replayName := strings.TrimSpace(req.ReplayName)
	if replayName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ReplayName is required"))
		return
	}
	archiveName, err := h.parseArchiveARN(req.EventSourceArn)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	if req.EventStartTime <= 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("EventStartTime is required"))
		return
	}
	ctx := context.Background()
	archive, err := h.Store.GetArchive(ctx, archiveName)
	if err != nil {
		if errors.Is(err, state.ErrEventBridgeArchiveNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Archive not found",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load archive"))
		return
	}
	destBus := archive.EventBusName
	if req.Destination != nil && strings.TrimSpace(req.Destination.Arn) != "" {
		b, err := h.parseEventBusARN(req.Destination.Arn)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("invalid Destination.Arn"))
			return
		}
		destBus = b
	} else {
		writeServiceError(w, op.Protocol, awserrors.Validation("Destination is required"))
		return
	}
	startTime := time.Unix(int64(req.EventStartTime), 0).UTC()
	endTime := time.Now().UTC()
	if req.EventEndTime > 0 {
		endTime = time.Unix(int64(req.EventEndTime), 0).UTC()
	}
	now := time.Now().UTC()
	replay := state.StoredEventBridgeReplay{
		ReplayName:     replayName,
		ReplayARN:      h.replayARN(replayName),
		ArchiveName:    archive.Name,
		ArchiveARN:     archive.ARN,
		State:          "RUNNING",
		EventStartTime: startTime.Format(time.RFC3339),
		EventEndTime:   endTime.Format(time.RFC3339),
		DestinationBus: destBus,
		CreationTime:   now.Format(time.RFC3339),
		ReplayStart:    now.Format(time.RFC3339),
	}
	if err := h.Store.PutReplay(ctx, replay); err != nil {
		if errors.Is(err, state.ErrEventBridgeReplayExists) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceAlreadyExistsException",
				"Replay "+replayName+" already exists",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to start replay"))
		return
	}

	replayErr := h.runReplay(ctx, archive.Name, destBus, replay.EventStartTime, replay.EventEndTime)
	replayEnd := time.Now().UTC()
	replay.ReplayEnd = replayEnd.Format(time.RFC3339)
	if replayErr != nil {
		replay.State = "FAILED"
	} else {
		replay.State = "COMPLETED"
	}
	_ = h.Store.UpdateReplay(ctx, replay)

	writeJSON(w, op.Protocol, map[string]any{
		"ReplayArn":    replay.ReplayARN,
		"ReplayName":   replay.ReplayName,
		"State":        replay.State,
		"CreationTime": eventsTimestamp(replay.CreationTime),
	})
}

func (h *Handler) runReplay(ctx context.Context, archiveName, destBus, startRFC, endRFC string) error {
	events, err := h.Store.ListArchiveEvents(ctx, archiveName, startRFC, endRFC)
	if err != nil {
		return err
	}
	rules, err := h.Store.ListRules(ctx, destBus)
	if err != nil {
		return err
	}
	for i := range events {
		ev := &events[i]
		payload := []byte(ev.PayloadJSON)
		var detail map[string]any
		if err := json.Unmarshal([]byte(ev.Detail), &detail); err != nil {
			detail = map[string]any{}
		}
		if err := h.routeEventToRules(ctx, destBus, rules, ev.Source, ev.DetailType, detail, payload); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) describeReplay(w http.ResponseWriter, op contracts.Operation, body []byte) {
	replay, ok := h.loadReplay(w, op, body)
	if !ok {
		return
	}
	writeJSON(w, op.Protocol, replayResponse(replay))
}

func (h *Handler) listReplays(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req listReplaysRequest
	_ = json.Unmarshal(body, &req)
	replays, err := h.Store.ListReplays(context.Background(), req.EventSourceArn)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list replays"))
		return
	}
	out := make([]map[string]any, 0, len(replays))
	for i := range replays {
		out = append(out, replayResponse(&replays[i]))
	}
	writeJSON(w, op.Protocol, map[string]any{"Replays": out})
}

func (h *Handler) cancelReplay(w http.ResponseWriter, op contracts.Operation, body []byte) {
	replay, ok := h.loadReplay(w, op, body)
	if !ok {
		return
	}
	if strings.EqualFold(replay.State, "RUNNING") {
		replay.State = "CANCELLED"
		replay.ReplayEnd = time.Now().UTC().Format(time.RFC3339)
		_ = h.Store.UpdateReplay(context.Background(), *replay)
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) loadReplay(w http.ResponseWriter, op contracts.Operation, body []byte) (*state.StoredEventBridgeReplay, bool) {
	var req namedReplayRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return nil, false
	}
	name := strings.TrimSpace(req.ReplayName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ReplayName is required"))
		return nil, false
	}
	replay, err := h.Store.GetReplay(context.Background(), name)
	if err != nil {
		if errors.Is(err, state.ErrEventBridgeReplayNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Replay not found",
				http.StatusBadRequest,
				nil,
			))
			return nil, false
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load replay"))
		return nil, false
	}
	return replay, true
}

func replayResponse(replay *state.StoredEventBridgeReplay) map[string]any {
	out := map[string]any{
		"ReplayArn":      replay.ReplayARN,
		"ReplayName":     replay.ReplayName,
		"EventSourceArn": replay.ArchiveARN,
		"State":          replay.State,
		"CreationTime":   eventsTimestamp(replay.CreationTime),
	}
	if replay.EventStartTime != "" {
		if t, err := time.Parse(time.RFC3339, replay.EventStartTime); err == nil {
			out["EventStartTime"] = float64(t.Unix())
		}
	}
	if replay.EventEndTime != "" {
		if t, err := time.Parse(time.RFC3339, replay.EventEndTime); err == nil {
			out["EventEndTime"] = float64(t.Unix())
		}
	}
	if replay.ReplayStart != "" {
		if t, err := time.Parse(time.RFC3339, replay.ReplayStart); err == nil {
			out["ReplayStartTime"] = float64(t.Unix())
		}
	}
	if replay.ReplayEnd != "" {
		if t, err := time.Parse(time.RFC3339, replay.ReplayEnd); err == nil {
			out["ReplayEndTime"] = float64(t.Unix())
		}
	}
	return out
}

func (h *Handler) replayARN(name string) string {
	return "arn:aws:events:" + h.Region + ":" + h.AccountID + ":replay/" + name
}
