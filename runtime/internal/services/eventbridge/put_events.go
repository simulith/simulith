package eventbridge

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

type putEventsEntry struct {
	Source       string   `json:"Source"`
	DetailType   string   `json:"DetailType"`
	Detail       string   `json:"Detail"`
	EventBusName string   `json:"EventBusName"`
	Time         string   `json:"Time"`
	Resources    []string `json:"Resources"`
}

func (h *Handler) putEvents(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		Entries []putEventsEntry `json:"Entries"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	if len(req.Entries) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("Entries is required"))
		return
	}
	if len(req.Entries) > 10 {
		writeServiceError(w, op.Protocol, awserrors.Validation("maximum 10 entries per request"))
		return
	}

	ctx := context.Background()

	outEntries := make([]map[string]any, 0, len(req.Entries))
	failed := 0
	now := time.Now().UTC()

	for i, entry := range req.Entries {
		bus := strings.TrimSpace(entry.EventBusName)
		if bus == "" {
			bus = defaultBusName
		}
		if err := h.ensureBusExists(ctx, bus); err != nil {
			failed++
			continue
		}
		rules, err := h.Store.ListRules(ctx, bus)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to list rules"))
			return
		}
		source := strings.TrimSpace(entry.Source)
		detailType := strings.TrimSpace(entry.DetailType)
		if source == "" || detailType == "" {
			failed++
			continue
		}
		detailStr := strings.TrimSpace(entry.Detail)
		if detailStr == "" {
			detailStr = "{}"
		}
		var detail map[string]any
		if err := json.Unmarshal([]byte(detailStr), &detail); err != nil {
			failed++
			continue
		}

		eventTime := now
		if ts := strings.TrimSpace(entry.Time); ts != "" {
			if parsed, err := time.Parse(time.RFC3339, ts); err == nil {
				eventTime = parsed.UTC()
			}
		}

		eventID, err := randomHex(16)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to generate event id"))
			return
		}
		eventPayload, err := customEventJSON(h.Region, h.AccountID, eventID, source, detailType, detailStr, eventTime, entry.Resources)
		if err != nil {
			failed++
			continue
		}

		if err := h.routeEventToRules(ctx, bus, rules, source, detailType, detail, eventPayload); err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to route event"))
			return
		}
		if err := h.captureArchiveEvents(ctx, bus, source, detailType, detailStr, detail, eventTime, eventID, eventPayload); err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to archive event"))
			return
		}
		if h.SchemaDiscovery != nil {
			_ = h.SchemaDiscovery.DiscoverFromEvent(ctx, bus, source, detailType, detailStr)
		}

		outEntries = append(outEntries, map[string]any{
			"EventId": eventID,
		})
		_ = i
	}

	writeJSON(w, op.Protocol, map[string]any{
		"FailedEntryCount": failed,
		"Entries":          outEntries,
	})
}

func (h *Handler) routeEventToRules(
	ctx context.Context,
	bus string,
	rules []state.StoredEventBridgeRule,
	source, detailType string,
	detail map[string]any,
	eventPayload []byte,
) error {
	if h.Lambda == nil {
		return nil
	}
	for i := range rules {
		rule := &rules[i]
		if !strings.EqualFold(rule.State, "ENABLED") {
			continue
		}
		if strings.TrimSpace(rule.EventPattern) == "" {
			continue
		}
		if !strings.EqualFold(rule.EventBusName, bus) {
			continue
		}
		ok, err := matchesEventPattern(rule.EventPattern, source, detailType, detail)
		if err != nil || !ok {
			continue
		}
		if err := h.invokeRuleTargets(ctx, rule, eventPayload); err != nil {
			return err
		}
	}
	return nil
}

func customEventJSON(region, accountID, id, source, detailType, detail string, t time.Time, resources []string) ([]byte, error) {
	if resources == nil {
		resources = []string{}
	}
	var detailObj any
	if err := json.Unmarshal([]byte(detail), &detailObj); err != nil {
		return nil, err
	}
	payload := map[string]any{
		"version":     "0",
		"id":          id,
		"detail-type": detailType,
		"source":      source,
		"account":     accountID,
		"time":        t.Format(time.RFC3339),
		"region":      region,
		"resources":   resources,
		"detail":      detailObj,
	}
	return json.Marshal(payload)
}

func (h *Handler) invokeRuleTargets(ctx context.Context, rule *state.StoredEventBridgeRule, eventPayload []byte) error {
	targets, err := h.Store.ListTargets(ctx, rule.EventBusName, rule.Name)
	if err != nil {
		return err
	}
	for _, t := range targets {
		payload := eventPayload
		if strings.TrimSpace(t.InputJSON) != "" {
			payload = []byte(t.InputJSON)
		}
		fn, ok := functionNameFromARN(t.ARN)
		if !ok {
			if h.Logger != nil {
				h.Logger.Warn("eventbridge skip non-lambda target", "rule", rule.Name, "arn", t.ARN)
			}
			continue
		}
		if err := h.Lambda.InvokeSync(ctx, fn, payload); err != nil {
			if h.Logger != nil {
				h.Logger.Error("eventbridge invoke failed", "rule", rule.Name, "function", fn, "error", err)
			}
			continue
		}
	}
	return nil
}
