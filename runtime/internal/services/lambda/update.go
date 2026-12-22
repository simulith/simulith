package lambda

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

type updateFunctionCodeRequest struct {
	ZipFile string `json:"ZipFile"`
}

func (h *Handler) updateFunctionCode(w http.ResponseWriter, r *http.Request, name string) {
	fn, err := h.Store.GetFunction(r.Context(), name)
	if err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function not found: %s", h.functionArn(name)))
			return
		}
		h.Logger.Error("lambda updateFunctionCode: get failed", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to load function")
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "failed to read request body")
		return
	}

	var req updateFunctionCodeRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "invalid JSON: "+err.Error())
		return
	}
	if req.ZipFile == "" {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "ZipFile is required")
		return
	}

	zipBytes, err := decodeZipFile(req.ZipFile)
	if err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", err.Error())
		return
	}

	sum := sha256.Sum256(zipBytes)
	codeSha256 := base64.StdEncoding.EncodeToString(sum[:])

	zipDir := filepath.Join(h.Store.LambdaDataDir(), name)
	if err := os.MkdirAll(zipDir, 0o755); err != nil {
		h.Logger.Error("lambda updateFunctionCode: mkdir failed", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to update function code")
		return
	}
	zipPath := filepath.Join(zipDir, "code.zip")
	if err := os.WriteFile(zipPath, zipBytes, 0o644); err != nil {
		h.Logger.Error("lambda updateFunctionCode: write zip failed", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to store function code")
		return
	}

	fn.CodeSize = int64(len(zipBytes))
	fn.CodeSha256 = codeSha256
	fn.RevisionID = newRevisionID()
	fn.LastModified = time.Now().UTC()

	if err := h.Store.UpdateFunction(r.Context(), fn); err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function not found: %s", h.functionArn(name)))
			return
		}
		h.Logger.Error("lambda updateFunctionCode: store failed", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to persist function metadata")
		return
	}

	writeJSON(w, http.StatusOK, toFunctionConfiguration(fn))
}
