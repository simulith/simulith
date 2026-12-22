package admin

import (
	"net/http"
)

type eventBridgeTargetPeek struct {
	ID        string `json:"id"`
	ARN       string `json:"arn"`
	InputJSON string `json:"inputJson,omitempty"`
}

type eventBridgeRulePeek struct {
	Name               string                   `json:"name"`
	ARN                string                   `json:"arn"`
	ScheduleExpression string                   `json:"scheduleExpression"`
	State              string                   `json:"state"`
	Description        string                   `json:"description,omitempty"`
	EventBusName       string                   `json:"eventBusName"`
	LastInvokedAt      string                   `json:"lastInvokedAt,omitempty"`
	CreatedAt          string                   `json:"createdAt,omitempty"`
	Targets            []eventBridgeTargetPeek  `json:"targets"`
}

func (h *Handler) eventBridgeRules(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	rules, err := h.store.ListRules(r.Context(), "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	out := make([]eventBridgeRulePeek, 0, len(rules))
	for _, rule := range rules {
		targets, err := h.store.ListTargets(r.Context(), rule.EventBusName, rule.Name)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		peekTargets := make([]eventBridgeTargetPeek, 0, len(targets))
		for _, t := range targets {
			peekTargets = append(peekTargets, eventBridgeTargetPeek{
				ID:        t.TargetID,
				ARN:       t.ARN,
				InputJSON: t.InputJSON,
			})
		}
		out = append(out, eventBridgeRulePeek{
			Name:               rule.Name,
			ARN:                rule.ARN,
			ScheduleExpression: rule.ScheduleExpression,
			State:              rule.State,
			Description:        rule.Description,
			EventBusName:       rule.EventBusName,
			LastInvokedAt:      rule.LastInvokedAt,
			CreatedAt:          rule.CreatedAt,
			Targets:            peekTargets,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"rules":  out,
	})
}
