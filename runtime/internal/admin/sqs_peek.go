package admin

import (
	"net/http"
)

type peekMessage struct {
	MessageID    string `json:"messageId"`
	Body         string `json:"body"`
	MD5Body      string `json:"md5Body"`
	DelaySeconds int    `json:"delaySeconds"`
	VisibleAfter string `json:"visibleAfter"`
	ReceiveCount int    `json:"receiveCount"`
}

func (h *Handler) sqsMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	queueName := r.URL.Query().Get("queueName")
	if queueName == "" {
		writeError(w, http.StatusBadRequest, "queueName query parameter is required")
		return
	}

	all, err := h.store.ListAllMessages(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	var messages []peekMessage
	for _, msg := range all {
		if msg.QueueName != queueName {
			continue
		}
		messages = append(messages, peekMessage{
			MessageID:    msg.MessageID,
			Body:         msg.Body,
			MD5Body:      msg.MD5Body,
			DelaySeconds: msg.DelaySeconds,
			VisibleAfter: msg.VisibleAfter,
			ReceiveCount: msg.ReceiveCount,
		})
	}
	if messages == nil {
		messages = []peekMessage{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"queueName": queueName,
		"messages":  messages,
	})
}
