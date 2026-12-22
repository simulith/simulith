package cloudformation

import (
	"io"
	"net/http"
)

// ServeCfnResponse handles provider PUT/POST to the simulated ResponseURL.
func (h *Handler) ServeCfnResponse(w http.ResponseWriter, r *http.Request) {
	if h.Engine == nil || h.Engine.CfnResponses == nil {
		http.Error(w, "cfn response handler not configured", http.StatusServiceUnavailable)
		return
	}
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := r.URL.Query().Get("token")
	if token == "" {
		http.Error(w, "missing token", http.StatusBadRequest)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "read body", http.StatusBadRequest)
		return
	}
	body, err := parseCfnResponseBody(raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.Engine.CfnResponses.deliver(token, body); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusOK)
}