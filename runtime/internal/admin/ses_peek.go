package admin

import (
	"encoding/json"
	"net/http"
	"strconv"
)

type sesOutboxPeek struct {
	MessageID    string   `json:"messageId"`
	Source       string   `json:"source"`
	Destinations []string `json:"destinations"`
	Subject      string   `json:"subject,omitempty"`
	HTMLBody     string   `json:"htmlBody,omitempty"`
	TextBody     string   `json:"textBody,omitempty"`
	RawData      string   `json:"rawData,omitempty"`
	TemplateName string   `json:"templateName,omitempty"`
	TemplateData string   `json:"templateData,omitempty"`
	CreatedAt    string   `json:"createdAt,omitempty"`
}

func (h *Handler) sesOutbox(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.sesOutboxList(w, r)
	case http.MethodDelete:
		h.sesOutboxDelete(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) sesOutboxDelete(w http.ResponseWriter, r *http.Request) {
	messageID := r.URL.Query().Get("messageId")
	if messageID == "" {
		writeError(w, http.StatusBadRequest, "messageId is required")
		return
	}
	ok, err := h.store.DeleteOutboxMessage(r.Context(), messageID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "message not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":    "ok",
		"action":    "delete",
		"messageId": messageID,
	})
}

func (h *Handler) sesOutboxList(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		if n > 200 {
			n = 200
		}
		limit = n
	}

	msgs, err := h.store.ListOutboxMessages(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	out := make([]sesOutboxPeek, 0, len(msgs))
	for _, m := range msgs {
		dest := parseDestinationsJSON(m.Destinations)
		out = append(out, sesOutboxPeek{
			MessageID:    m.MessageID,
			Source:       m.Source,
			Destinations: dest,
			Subject:      m.Subject,
			HTMLBody:     m.HTMLBody,
			TextBody:     m.TextBody,
			RawData:      m.RawData,
			TemplateName: m.TemplateName,
			TemplateData: m.TemplateData,
			CreatedAt:    m.CreatedAt,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"messages": out,
	})
}

func parseDestinationsJSON(raw string) []string {
	if raw == "" {
		return []string{}
	}
	var dest []string
	if err := json.Unmarshal([]byte(raw), &dest); err != nil {
		return []string{raw}
	}
	return dest
}
