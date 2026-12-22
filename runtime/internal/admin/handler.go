package admin

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/seed"
	"github.com/simulith/simulith/runtime/internal/services/costexplorer"
	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	apiPrefix        = "/_simulith/v1"
	maxSnapshotBytes = 32 << 20 // 32 MiB
)

// Handler serves local admin routes under /_simulith/v1/.
type Handler struct {
	store    *state.SQLiteStore
	cfg      config.Runtime
	recorder *Recorder
}

// NewHandler builds admin handlers using the runtime's open SQLite store.
func NewHandler(store *state.SQLiteStore, cfg config.Runtime, recorder ...*Recorder) *Handler {
	var rec *Recorder
	if len(recorder) > 0 && recorder[0] != nil {
		rec = recorder[0]
	} else {
		rec = NewRecorder(defaultRecorderCapacity)
	}
	return &Handler{store: store, cfg: cfg, recorder: rec}
}

// Recorder returns the active in-memory request recorder.
func (h *Handler) Recorder() *Recorder {
	return h.recorder
}

// Register attaches admin routes to mux. Register before the AWS catch-all handler.
func Register(mux *http.ServeMux, store *state.SQLiteStore, cfg config.Runtime, recorder ...*Recorder) *Handler {
	h := NewHandler(store, cfg, recorder...)
	mux.Handle(apiPrefix+"/", h)
	return h
}

// ServeHTTP dispatches /_simulith/v1/* admin routes.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	sub := strings.TrimPrefix(r.URL.Path, apiPrefix)
	sub = strings.TrimPrefix(sub, "/")
	switch sub {
	case "status":
		h.status(w, r)
	case "seed":
		h.seed(w, r)
	case "reset":
		h.reset(w, r)
	case "snapshot":
		h.snapshot(w, r)
	case "sqs/messages":
		h.sqsMessages(w, r)
	case "eventbridge/rules":
		h.eventBridgeRules(w, r)
	case "ses/outbox":
		h.sesOutbox(w, r)
	case "sns/messages":
		h.snsMessages(w, r)
	case "cloudwatch/events":
		h.cloudWatchEvents(w, r)
	case "inspector/requests":
		h.inspectorRequests(w, r)
	case "inspector/clear":
		h.inspectorClear(w, r)
	case "cost/months":
		h.costMonths(w, r)
	case "cost/inventory/refresh":
		h.costInventoryRefresh(w, r)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (h *Handler) inspectorRequests(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	service := r.URL.Query().Get("service")
	status := r.URL.Query().Get("status")
	search := r.URL.Query().Get("search")

	requests, total, errorCount := h.recorder.List(limit, service, status, search)
	if requests == nil {
		requests = []*InspectorRequest{}
	}

	writeJSON(w, http.StatusOK, InspectorResponse{
		Status:        "ok",
		Requests:      requests,
		TotalRecorded: total,
		ErrorCount:    errorCount,
	})
}

func (h *Handler) inspectorClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	h.recorder.Clear()
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"action": "clear",
	})
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"listen": h.cfg.ListenAddr(),
		"region": h.cfg.Auth.Region,
	})
}

func (h *Handler) seed(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	fixture, err := seed.Load("")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	ctx := r.Context()
	if err := seed.ClearTargets(ctx, h.store, seed.ClearOptions{}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := seed.Apply(ctx, h.store, fixture, seed.ApplyOptions{
		Region: h.cfg.Auth.Region,
		Host:   h.cfg.Host,
		Port:   h.cfg.Port,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if err := costexplorer.SyncInventoryForDay(ctx, h.store, time.Now().UTC()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"action": "seed",
	})
}

func (h *Handler) reset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	if err := h.store.ResetLocalState(context.Background()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"action": "reset",
	})
}

func (h *Handler) costInventoryRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err := costexplorer.SyncInventoryForDay(r.Context(), h.store, time.Now().UTC()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"action": "cost_inventory_refresh",
	})
}

func (h *Handler) costMonths(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	months, err := h.store.ListCostUsageMonths(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"months": months,
	})
}
