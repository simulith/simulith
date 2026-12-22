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

type createArchiveRequest struct {
	ArchiveName    string `json:"ArchiveName"`
	EventSourceArn string `json:"EventSourceArn"`
	Description    string `json:"Description"`
	EventPattern   string `json:"EventPattern"`
	RetentionDays  *int64 `json:"RetentionDays"`
}

type namedArchiveRequest struct {
	ArchiveName string `json:"ArchiveName"`
}

type listArchivesRequest struct {
	EventSourceArn string `json:"EventSourceArn"`
	NamePrefix     string `json:"NamePrefix"`
}

type updateArchiveRequest struct {
	ArchiveName   string `json:"ArchiveName"`
	Description   string `json:"Description"`
	EventPattern  string `json:"EventPattern"`
	RetentionDays *int64 `json:"RetentionDays"`
}

func (h *Handler) createArchive(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req createArchiveRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.ArchiveName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ArchiveName is required"))
		return
	}
	pattern := strings.TrimSpace(req.EventPattern)
	if pattern == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("EventPattern is required"))
		return
	}
	bus, err := h.parseEventBusARN(req.EventSourceArn)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	ctx := context.Background()
	if err := h.ensureBusExists(ctx, bus); err != nil {
		if errors.Is(err, state.ErrEventBridgeBusNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Event bus not found",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load event bus"))
		return
	}
	retention := int64(7)
	if req.RetentionDays != nil && *req.RetentionDays > 0 {
		retention = *req.RetentionDays
	}
	now := time.Now().UTC().Format(time.RFC3339)
	archive := state.StoredEventBridgeArchive{
		Name:           name,
		ARN:            h.archiveARN(name),
		EventBusName:   bus,
		EventSourceARN: h.busARN(bus),
		EventPattern:   pattern,
		Description:    strings.TrimSpace(req.Description),
		State:          "ENABLED",
		RetentionDays:  retention,
		CreationTime:   now,
	}
	if err := h.Store.PutArchive(ctx, archive); err != nil {
		if errors.Is(err, state.ErrEventBridgeArchiveExists) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceAlreadyExistsException",
				"Archive "+name+" already exists",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to create archive"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"ArchiveArn":   archive.ARN,
		"ArchiveName":  archive.Name,
		"CreationTime": eventsTimestamp(archive.CreationTime),
		"State":        archive.State,
	})
}

func (h *Handler) describeArchive(w http.ResponseWriter, op contracts.Operation, body []byte) {
	archive, ok := h.loadArchive(w, op, body)
	if !ok {
		return
	}
	writeJSON(w, op.Protocol, archiveResponse(archive))
}

func (h *Handler) listArchives(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req listArchivesRequest
	_ = json.Unmarshal(body, &req)
	archives, err := h.Store.ListArchives(context.Background(), req.EventSourceArn, req.NamePrefix)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list archives"))
		return
	}
	out := make([]map[string]any, 0, len(archives))
	for i := range archives {
		out = append(out, archiveResponse(&archives[i]))
	}
	writeJSON(w, op.Protocol, map[string]any{"Archives": out})
}

func (h *Handler) updateArchive(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req updateArchiveRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.ArchiveName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ArchiveName is required"))
		return
	}
	archive, err := h.Store.GetArchive(context.Background(), name)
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
	if d := strings.TrimSpace(req.Description); d != "" || req.Description == "" {
		archive.Description = req.Description
	}
	if p := strings.TrimSpace(req.EventPattern); p != "" {
		archive.EventPattern = p
	}
	if req.RetentionDays != nil && *req.RetentionDays > 0 {
		archive.RetentionDays = *req.RetentionDays
	}
	if err := h.Store.UpdateArchive(context.Background(), *archive); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update archive"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) deleteArchive(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req namedArchiveRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.ArchiveName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ArchiveName is required"))
		return
	}
	ok, err := h.Store.DeleteArchive(context.Background(), name)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete archive"))
		return
	}
	if !ok {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"ResourceNotFoundException",
			"Archive not found",
			http.StatusBadRequest,
			nil,
		))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) loadArchive(w http.ResponseWriter, op contracts.Operation, body []byte) (*state.StoredEventBridgeArchive, bool) {
	var req namedArchiveRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return nil, false
	}
	name := strings.TrimSpace(req.ArchiveName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ArchiveName is required"))
		return nil, false
	}
	archive, err := h.Store.GetArchive(context.Background(), name)
	if err != nil {
		if errors.Is(err, state.ErrEventBridgeArchiveNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Archive not found",
				http.StatusBadRequest,
				nil,
			))
			return nil, false
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load archive"))
		return nil, false
	}
	return archive, true
}

func archiveResponse(archive *state.StoredEventBridgeArchive) map[string]any {
	out := map[string]any{
		"ArchiveArn":     archive.ARN,
		"ArchiveName":    archive.Name,
		"EventSourceArn": archive.EventSourceARN,
		"EventPattern":   archive.EventPattern,
		"Description":    archive.Description,
		"State":          archive.State,
		"RetentionDays":  archive.RetentionDays,
		"EventCount":     archive.EventCount,
		"SizeBytes":      archive.SizeBytes,
		"CreationTime":   eventsTimestamp(archive.CreationTime),
	}
	return out
}

func (h *Handler) archiveARN(name string) string {
	return "arn:aws:events:" + h.Region + ":" + h.AccountID + ":archive/" + name
}

func (h *Handler) parseEventBusARN(arn string) (string, error) {
	arn = strings.TrimSpace(arn)
	if arn == "" {
		return "", errors.New("EventSourceArn is required")
	}
	const marker = ":event-bus/"
	idx := strings.Index(arn, marker)
	if idx < 0 {
		return "", errors.New("invalid EventSourceArn")
	}
	bus := strings.TrimSpace(arn[idx+len(marker):])
	if bus == "" {
		return "", errors.New("invalid EventSourceArn")
	}
	return bus, nil
}

func (h *Handler) parseArchiveARN(arn string) (string, error) {
	arn = strings.TrimSpace(arn)
	if arn == "" {
		return "", errors.New("EventSourceArn is required")
	}
	const marker = ":archive/"
	idx := strings.Index(arn, marker)
	if idx < 0 {
		return "", errors.New("invalid archive ARN")
	}
	name := strings.TrimSpace(arn[idx+len(marker):])
	if name == "" {
		return "", errors.New("invalid archive ARN")
	}
	return name, nil
}

func eventsTimestamp(rfc3339 string) float64 {
	t, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return float64(time.Now().UTC().Unix())
	}
	return float64(t.Unix())
}

func (h *Handler) captureArchiveEvents(
	ctx context.Context,
	bus, source, detailType, detailStr string,
	detail map[string]any,
	eventTime time.Time,
	eventID string,
	eventPayload []byte,
) error {
	archives, err := h.Store.ListArchives(ctx, h.busARN(bus), "")
	if err != nil {
		return err
	}
	if len(archives) == 0 {
		return nil
	}
	ts := eventTime.UTC().Format(time.RFC3339)
	for i := range archives {
		arch := &archives[i]
		if !strings.EqualFold(arch.State, "ENABLED") {
			continue
		}
		if !strings.EqualFold(arch.EventBusName, bus) {
			continue
		}
		ok, err := matchesEventPattern(arch.EventPattern, source, detailType, detail)
		if err != nil || !ok {
			continue
		}
		if arch.RetentionDays > 0 {
			cutoff := eventTime.Add(-time.Duration(arch.RetentionDays) * 24 * time.Hour).UTC().Format(time.RFC3339)
			_ = h.Store.PurgeArchiveEventsBefore(ctx, arch.Name, cutoff)
		}
		ev := state.StoredArchiveEvent{
			ArchiveName: arch.Name,
			EventID:     eventID,
			EventTime:   ts,
			Source:      source,
			DetailType:  detailType,
			Detail:      detailStr,
			PayloadJSON: string(eventPayload),
		}
		if err := h.Store.AppendArchiveEvent(ctx, ev); err != nil {
			return err
		}
	}
	return nil
}
