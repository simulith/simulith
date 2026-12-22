package admin

import (
	"net/http"
	"strconv"
)

type cloudWatchEventPeek struct {
	TimestampMs   int64  `json:"timestampMs"`
	Message       string `json:"message"`
	IngestionTime int64  `json:"ingestionTimeMs,omitempty"`
}

func (h *Handler) cloudWatchEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	group := r.URL.Query().Get("logGroupName")
	stream := r.URL.Query().Get("logStreamName")
	if group == "" || stream == "" {
		writeError(w, http.StatusBadRequest, "logGroupName and logStreamName are required")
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

	events, err := h.store.ListLogEvents(r.Context(), group, stream, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	out := make([]cloudWatchEventPeek, 0, len(events))
	for _, ev := range events {
		out = append(out, cloudWatchEventPeek{
			TimestampMs:   ev.TimestampMs,
			Message:       ev.Message,
			IngestionTime: ev.IngestionTime,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"logGroupName":  group,
		"logStreamName": stream,
		"events":        out,
	})
}
