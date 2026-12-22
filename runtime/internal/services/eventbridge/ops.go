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

// ServeOperation routes AWSEvents.* operations.
func (h *Handler) ServeOperation(w http.ResponseWriter, op contracts.Operation, body []byte) bool {
	switch op.Name {
	case "PutRule":
		h.putRule(w, op, body)
	case "DeleteRule":
		h.deleteRule(w, op, body)
	case "DescribeRule":
		h.describeRule(w, op, body)
	case "ListRules":
		h.listRules(w, op, body)
	case "EnableRule":
		h.setRuleState(w, op, body, "ENABLED")
	case "DisableRule":
		h.setRuleState(w, op, body, "DISABLED")
	case "PutTargets":
		h.putTargets(w, op, body)
	case "RemoveTargets":
		h.removeTargets(w, op, body)
	case "ListTargetsByRule":
		h.listTargetsByRule(w, op, body)
	case "PutEvents":
		h.putEvents(w, op, body)
	case "CreateEventBus":
		h.createEventBus(w, op, body)
	case "DeleteEventBus":
		h.deleteEventBus(w, op, body)
	case "DescribeEventBus":
		h.describeEventBus(w, op, body)
	case "ListEventBuses":
		h.listEventBuses(w, op, body)
	case "CreateArchive":
		h.createArchive(w, op, body)
	case "DescribeArchive":
		h.describeArchive(w, op, body)
	case "ListArchives":
		h.listArchives(w, op, body)
	case "UpdateArchive":
		h.updateArchive(w, op, body)
	case "DeleteArchive":
		h.deleteArchive(w, op, body)
	case "StartReplay":
		h.startReplay(w, op, body)
	case "DescribeReplay":
		h.describeReplay(w, op, body)
	case "ListReplays":
		h.listReplays(w, op, body)
	case "CancelReplay":
		h.cancelReplay(w, op, body)
	default:
		writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported operation: "+op.Name))
	}
	return true
}

type putRuleRequest struct {
	Name               string `json:"Name"`
	ScheduleExpression string `json:"ScheduleExpression"`
	EventPattern       string `json:"EventPattern"`
	State              string `json:"State"`
	Description        string `json:"Description"`
	EventBusName       string `json:"EventBusName"`
}

type namedRuleRequest struct {
	Name         string `json:"Name"`
	EventBusName string `json:"EventBusName"`
	Force        bool   `json:"Force"`
}

type listRulesRequest struct {
	EventBusName string `json:"EventBusName"`
	NamePrefix   string `json:"NamePrefix"`
}

type putTargetsRequest struct {
	Rule         string          `json:"Rule"`
	EventBusName string          `json:"EventBusName"`
	Targets      []targetPayload `json:"Targets"`
}

type targetPayload struct {
	ID    string `json:"Id"`
	ARN   string `json:"Arn"`
	Input string `json:"Input"`
}

type removeTargetsRequest struct {
	Rule         string   `json:"Rule"`
	EventBusName string   `json:"EventBusName"`
	Ids          []string `json:"Ids"`
	Force        bool     `json:"Force"`
}

func (h *Handler) putRule(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req putRuleRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Name is required"))
		return
	}
	expr := strings.TrimSpace(req.ScheduleExpression)
	pattern := strings.TrimSpace(req.EventPattern)
	if expr == "" && pattern == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ScheduleExpression or EventPattern is required"))
		return
	}
	if expr != "" && pattern != "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ScheduleExpression and EventPattern are mutually exclusive"))
		return
	}
	if expr != "" && !isValidScheduleExpression(expr) {
		writeServiceError(w, op.Protocol, awserrors.Validation("ScheduleExpression must be rate(...) or cron(...)"))
		return
	}
	if pattern != "" {
		if !json.Valid([]byte(pattern)) {
			writeServiceError(w, op.Protocol, awserrors.Validation("EventPattern must be valid JSON"))
			return
		}
	}
	ruleState := strings.ToUpper(strings.TrimSpace(req.State))
	if ruleState == "" {
		ruleState = "ENABLED"
	}
	if ruleState != "ENABLED" && ruleState != "DISABLED" {
		writeServiceError(w, op.Protocol, awserrors.Validation("State must be ENABLED or DISABLED"))
		return
	}
	bus := strings.TrimSpace(req.EventBusName)
	if bus == "" {
		bus = defaultBusName
	}

	ctx := context.Background()
	if err := h.ensureBusExists(ctx, bus); err != nil {
		if errors.Is(err, state.ErrEventBridgeBusNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Event bus "+bus+" not found",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load event bus"))
		return
	}

	now := time.Now().UTC().Format(time.RFC3339)
	existing, err := h.Store.GetRule(ctx, bus, name)
	lastInvoked := ""
	createdAt := now
	if err == nil {
		lastInvoked = existing.LastInvokedAt
		createdAt = existing.CreatedAt
	} else if !errors.Is(err, state.ErrEventBridgeRuleNotFound) {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load rule"))
		return
	}

	arn := h.ruleARN(bus, name)
	stored := state.StoredEventBridgeRule{
		Name:               name,
		ARN:                arn,
		ScheduleExpression: expr,
		EventPattern:       pattern,
		State:              ruleState,
		Description:        strings.TrimSpace(req.Description),
		EventBusName:       bus,
		LastInvokedAt:      lastInvoked,
		CreatedAt:          createdAt,
	}
	if err := h.Store.PutRule(ctx, stored); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store rule"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{"RuleArn": arn})
}

func (h *Handler) deleteRule(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req namedRuleRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Name is required"))
		return
	}
	bus := strings.TrimSpace(req.EventBusName)
	if bus == "" {
		bus = defaultBusName
	}
	ctx := context.Background()
	if !req.Force {
		targets, err := h.Store.ListTargets(ctx, bus, name)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to list targets"))
			return
		}
		if len(targets) > 0 {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ValidationException",
				"Rule has targets; remove them first or set Force=true",
				http.StatusBadRequest,
				nil,
			))
			return
		}
	}
	ok, err := h.Store.DeleteRule(ctx, bus, name)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete rule"))
		return
	}
	if !ok {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"ResourceNotFoundException",
			"Rule not found",
			http.StatusBadRequest,
			nil,
		))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) describeRule(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req namedRuleRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Name is required"))
		return
	}
	bus := strings.TrimSpace(req.EventBusName)
	if bus == "" {
		bus = defaultBusName
	}
	rule, err := h.Store.GetRule(context.Background(), bus, name)
	if err != nil {
		if errors.Is(err, state.ErrEventBridgeRuleNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Rule not found",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load rule"))
		return
	}
	writeJSON(w, op.Protocol, ruleResponse(rule))
}

func (h *Handler) listRules(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req listRulesRequest
	_ = json.Unmarshal(body, &req)
	bus := strings.TrimSpace(req.EventBusName)
	if bus != "" {
		if err := h.ensureBusExists(context.Background(), bus); err != nil {
			if errors.Is(err, state.ErrEventBridgeBusNotFound) {
				writeServiceError(w, op.Protocol, awserrors.ServiceFault(
					"ResourceNotFoundException",
					"Event bus "+bus+" not found",
					http.StatusBadRequest,
					nil,
				))
				return
			}
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to load event bus"))
			return
		}
	}
	rules, err := h.Store.ListRules(context.Background(), bus)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list rules"))
		return
	}
	prefix := strings.TrimSpace(req.NamePrefix)
	out := make([]map[string]any, 0, len(rules))
	for i := range rules {
		if prefix != "" && !strings.HasPrefix(rules[i].Name, prefix) {
			continue
		}
		out = append(out, ruleResponse(&rules[i]))
	}
	writeJSON(w, op.Protocol, map[string]any{"Rules": out})
}

func (h *Handler) setRuleState(w http.ResponseWriter, op contracts.Operation, body []byte, ruleState string) {
	var req namedRuleRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Name is required"))
		return
	}
	bus := strings.TrimSpace(req.EventBusName)
	if bus == "" {
		bus = defaultBusName
	}
	if err := h.Store.SetRuleState(context.Background(), bus, name, ruleState); err != nil {
		if errors.Is(err, state.ErrEventBridgeRuleNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Rule not found",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update rule"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) putTargets(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req putTargetsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	ruleName := strings.TrimSpace(req.Rule)
	if ruleName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Rule is required"))
		return
	}
	bus := strings.TrimSpace(req.EventBusName)
	if bus == "" {
		bus = defaultBusName
	}
	ctx := context.Background()
	if _, err := h.Store.GetRule(ctx, bus, ruleName); err != nil {
		if errors.Is(err, state.ErrEventBridgeRuleNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Rule not found",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load rule"))
		return
	}
	if len(req.Targets) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("Targets is required"))
		return
	}
	stored := make([]state.StoredEventBridgeTarget, 0, len(req.Targets))
	for _, t := range req.Targets {
		id := strings.TrimSpace(t.ID)
		arn := strings.TrimSpace(t.ARN)
		if id == "" || arn == "" {
			writeServiceError(w, op.Protocol, awserrors.Validation("each target requires Id and Arn"))
			return
		}
		stored = append(stored, state.StoredEventBridgeTarget{
			EventBusName: bus,
			RuleName:     ruleName,
			TargetID:     id,
			ARN:          arn,
			InputJSON:    t.Input,
		})
	}
	if err := h.Store.PutTargets(ctx, bus, ruleName, stored); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store targets"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"FailedEntryCount": 0,
		"FailedEntries":    []any{},
	})
}

func (h *Handler) removeTargets(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req removeTargetsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	ruleName := strings.TrimSpace(req.Rule)
	if ruleName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Rule is required"))
		return
	}
	if len(req.Ids) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("Ids is required"))
		return
	}
	bus := strings.TrimSpace(req.EventBusName)
	if bus == "" {
		bus = defaultBusName
	}
	if err := h.Store.RemoveTargets(context.Background(), bus, ruleName, req.Ids); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to remove targets"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"FailedEntryCount": 0,
		"FailedEntries":    []any{},
	})
}

func (h *Handler) listTargetsByRule(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req putTargetsRequest // Rule + EventBusName
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	ruleName := strings.TrimSpace(req.Rule)
	if ruleName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Rule is required"))
		return
	}
	bus := strings.TrimSpace(req.EventBusName)
	if bus == "" {
		bus = defaultBusName
	}
	targets, err := h.Store.ListTargets(context.Background(), bus, ruleName)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list targets"))
		return
	}
	out := make([]map[string]any, 0, len(targets))
	for _, t := range targets {
		item := map[string]any{"Id": t.TargetID, "Arn": t.ARN}
		if t.InputJSON != "" {
			item["Input"] = t.InputJSON
		}
		out = append(out, item)
	}
	writeJSON(w, op.Protocol, map[string]any{"Targets": out})
}

func ruleResponse(rule *state.StoredEventBridgeRule) map[string]any {
	out := map[string]any{
		"Name":         rule.Name,
		"Arn":          rule.ARN,
		"State":        rule.State,
		"EventBusName": rule.EventBusName,
	}
	if strings.TrimSpace(rule.Description) != "" {
		out["Description"] = rule.Description
	}
	if rule.ScheduleExpression != "" {
		out["ScheduleExpression"] = rule.ScheduleExpression
	}
	if rule.EventPattern != "" {
		out["EventPattern"] = rule.EventPattern
	}
	return out
}

func isValidScheduleExpression(expr string) bool {
	lower := strings.ToLower(strings.TrimSpace(expr))
	return strings.HasPrefix(lower, "rate(") || strings.HasPrefix(lower, "cron(")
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
