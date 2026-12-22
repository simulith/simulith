package lambda

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

type publishLayerVersionRequest struct {
	Content struct {
		ZipFile string `json:"ZipFile"`
	} `json:"Content"`
	CompatibleRuntimes []string `json:"CompatibleRuntimes"`
	Description        string   `json:"Description"`
}

type layerVersionResponse struct {
	LayerArn           string   `json:"LayerArn"`
	LayerVersionArn    string   `json:"LayerVersionArn"`
	Version            int64    `json:"Version"`
	CompatibleRuntimes []string `json:"CompatibleRuntimes,omitempty"`
	Description        string   `json:"Description,omitempty"`
	CreatedDate        string   `json:"CreatedDate"`
	CodeSize           int64    `json:"CodeSize"`
}

func toLayerVersionResponse(layer state.LambdaLayerVersion) layerVersionResponse {
	return layerVersionResponse{
		LayerArn:           layer.LayerArn,
		LayerVersionArn:    layer.LayerArn,
		Version:            int64(layer.Version),
		CompatibleRuntimes: layer.CompatibleRuntimes,
		Description:        layer.Description,
		CreatedDate:        formatLambdaTimestamp(layer.CreatedAt),
		CodeSize:           layer.CodeSize,
	}
}

func (h *Handler) serveLayerPath(w http.ResponseWriter, r *http.Request) bool {
	name, version, sub, ok := layerPathParts(r.URL.Path)
	if !ok {
		return false
	}
	switch {
	case r.Method == http.MethodPost && name != "" && sub == "versions" && version == 0:
		h.publishLayerVersion(w, r, name)
		return true
	case r.Method == http.MethodGet && name == "" && sub == "layers":
		h.listLayers(w, r)
		return true
	case r.Method == http.MethodGet && name != "" && sub == "versions" && version == 0:
		h.listLayerVersions(w, r, name)
		return true
	case r.Method == http.MethodGet && name != "" && sub == "versions" && version > 0:
		h.getLayerVersion(w, r, name, version)
		return true
	case r.Method == http.MethodDelete && name != "" && sub == "versions" && version > 0:
		h.deleteLayerVersion(w, r, name, version)
		return true
	default:
		writeError(w, http.StatusNotImplemented, "NotImplemented", "Lambda layer operation not implemented")
		return true
	}
}

func layerPathParts(path string) (name string, version int, sub string, ok bool) {
	// AWS SDK/CLI ListLayers uses GET /2018-10-31/layers (no trailing slash).
	if strings.TrimRight(path, "/") == layerAPIPrefix+"/layers" {
		return "", 0, "layers", true
	}
	prefix := layerAPIPrefix + "/layers/"
	if !strings.HasPrefix(path, prefix) {
		return "", 0, "", false
	}
	rest := strings.TrimPrefix(path, prefix)
	rest = strings.TrimRight(rest, "/")
	if rest == "" {
		return "", 0, "layers", true
	}
	parts := strings.Split(rest, "/")
	name = parts[0]
	if len(parts) == 1 {
		return name, 0, "", true
	}
	if parts[1] != "versions" {
		return "", 0, "", false
	}
	sub = "versions"
	if len(parts) == 2 {
		return name, 0, sub, true
	}
	version, err := strconv.Atoi(parts[2])
	if err != nil || version <= 0 {
		return "", 0, "", false
	}
	return name, version, sub, true
}

func (h *Handler) publishLayerVersion(w http.ResponseWriter, r *http.Request, layerName string) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "failed to read request body")
		return
	}
	var req publishLayerVersionRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "invalid JSON")
		return
	}
	if req.Content.ZipFile == "" {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "Content.ZipFile is required")
		return
	}
	zipBytes, err := decodeZipFile(req.Content.ZipFile)
	if err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "Content.ZipFile must be valid base64")
		return
	}

	sum := sha256Sum(zipBytes)
	layer := state.LambdaLayerVersion{
		LayerName:          layerName,
		CompatibleRuntimes: req.CompatibleRuntimes,
		Description:        req.Description,
		CodeSize:           int64(len(zipBytes)),
		CodeSha256:         sum,
		CreatedAt:          time.Now().UTC(),
	}
	// LayerArn filled after version assignment inside store.
	published, err := h.Store.PublishLayerVersion(r.Context(), layer, zipBytes)
	if err != nil {
		h.Logger.Error("lambda publishLayerVersion failed", "name", layerName, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to publish layer version")
		return
	}
	published.LayerArn = h.layerArn(layerName, published.Version)
	if err := h.Store.SetLayerVersionArn(r.Context(), published.LayerName, published.Version, published.LayerArn); err != nil {
		h.Logger.Error("lambda set layer arn failed", "name", layerName, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to publish layer version")
		return
	}

	writeJSON(w, http.StatusCreated, toLayerVersionResponse(published))
}

func (h *Handler) listLayers(w http.ResponseWriter, r *http.Request) {
	names, err := h.Store.ListLayerNames(r.Context())
	if err != nil {
		h.Logger.Error("lambda listLayers failed", "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to list layers")
		return
	}
	type listEntry struct {
		LayerName            string               `json:"LayerName"`
		LatestMatchingVersion layerVersionResponse `json:"LatestMatchingVersion"`
	}
	out := make([]listEntry, 0, len(names))
	for _, name := range names {
		versions, err := h.Store.ListLayerVersions(r.Context(), name)
		if err != nil || len(versions) == 0 {
			continue
		}
		out = append(out, listEntry{
			LayerName:            name,
			LatestMatchingVersion: toLayerVersionResponse(versions[0]),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"Layers": out})
}

func (h *Handler) listLayerVersions(w http.ResponseWriter, r *http.Request, layerName string) {
	layerName = normalizeLayerName(layerName)
	versions, err := h.Store.ListLayerVersions(r.Context(), layerName)
	if err != nil {
		if errors.Is(err, state.ErrLayerNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Layer not found: %s", layerName))
			return
		}
		h.Logger.Error("lambda listLayerVersions failed", "name", layerName, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to list layer versions")
		return
	}
	resp := make([]layerVersionResponse, 0, len(versions))
	for _, v := range versions {
		resp = append(resp, toLayerVersionResponse(v))
	}
	writeJSON(w, http.StatusOK, map[string]any{"LayerVersions": resp})
}

func (h *Handler) getLayerVersion(w http.ResponseWriter, r *http.Request, layerName string, version int) {
	layerName = normalizeLayerName(layerName)
	layer, err := h.Store.GetLayerVersion(r.Context(), layerName, version)
	if err != nil {
		if errors.Is(err, state.ErrLayerNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Layer version not found: %s:%d", layerName, version))
			return
		}
		h.Logger.Error("lambda getLayerVersion failed", "name", layerName, "version", version, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to get layer version")
		return
	}
	writeJSON(w, http.StatusOK, toLayerVersionResponse(layer))
}

func (h *Handler) deleteLayerVersion(w http.ResponseWriter, r *http.Request, layerName string, version int) {
	if err := h.Store.DeleteLayerVersion(r.Context(), layerName, version); err != nil {
		if errors.Is(err, state.ErrLayerNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Layer version not found: %s:%d", layerName, version))
			return
		}
		h.Logger.Error("lambda deleteLayerVersion failed", "name", layerName, "version", version, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to delete layer version")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func sha256Sum(data []byte) string {
	sum := sha256.Sum256(data)
	return base64.StdEncoding.EncodeToString(sum[:])
}
