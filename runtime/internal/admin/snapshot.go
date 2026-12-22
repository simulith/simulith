package admin

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/simulith/simulith/runtime/internal/snapshot"
)

func (h *Handler) snapshot(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.snapshotExport(w, r)
	case http.MethodPost:
		h.snapshotImport(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) snapshotExport(w http.ResponseWriter, r *http.Request) {
	doc, err := snapshot.Export(r.Context(), h.store)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (h *Handler) snapshotImport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxSnapshotBytes)
	defer func() { _ = r.Body.Close() }()

	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var doc snapshot.Document
	if err := json.Unmarshal(raw, &doc); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := doc.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	noReset := r.URL.Query().Get("noReset") == "true"
	if err := snapshot.Restore(r.Context(), h.store, &doc, snapshot.RestoreOptions{
		NoReset: noReset,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"action": "snapshot_import",
	})
}
