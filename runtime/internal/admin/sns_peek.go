package admin

import (
	"net/http"
	"strconv"
)

type snsMessagePeek struct {
	TopicARN    string `json:"topicArn"`
	MessageID   string `json:"messageId"`
	Subject     string `json:"subject,omitempty"`
	Body        string `json:"body"`
	PublishedAt string `json:"publishedAt,omitempty"`
}

func (h *Handler) snsMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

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

	topicARN := r.URL.Query().Get("topicArn")

	msgs, err := h.store.ListRecentMessages(r.Context(), topicARN, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	out := make([]snsMessagePeek, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, snsMessagePeek{
			TopicARN:    m.TopicARN,
			MessageID:   m.MessageID,
			Subject:     m.Subject,
			Body:        m.Body,
			PublishedAt: m.PublishedAt,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"messages": out,
	})
}
