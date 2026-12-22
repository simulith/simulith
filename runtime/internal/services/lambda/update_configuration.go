package lambda

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) updateFunctionConfiguration(w http.ResponseWriter, r *http.Request, name string) {
	fn, err := h.Store.GetFunction(r.Context(), name)
	if err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function not found: %s", h.functionArn(name)))
			return
		}
		h.Logger.Error("lambda updateFunctionConfiguration: get failed", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to load function")
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "failed to read request body")
		return
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "invalid JSON: "+err.Error())
		return
	}
	if len(fields) == 0 {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "at least one configuration field is required")
		return
	}

	if raw, ok := fields["Handler"]; ok {
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "Handler must be a string")
			return
		}
		fn.Handler = v
	}
	if raw, ok := fields["Role"]; ok {
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "Role must be a string")
			return
		}
		fn.Role = v
	}
	if raw, ok := fields["Description"]; ok {
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "Description must be a string")
			return
		}
		fn.Description = v
	}
	if raw, ok := fields["Runtime"]; ok {
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "Runtime must be a string")
			return
		}
		fn.Runtime = v
	}
	if raw, ok := fields["Timeout"]; ok {
		var timeout int
		if err := json.Unmarshal(raw, &timeout); err != nil {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "Timeout must be an integer")
			return
		}
		if timeout <= 0 {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "Timeout must be greater than 0")
			return
		}
		fn.Timeout = timeout
	}
	if raw, ok := fields["MemorySize"]; ok {
		var memorySize int
		if err := json.Unmarshal(raw, &memorySize); err != nil {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "MemorySize must be an integer")
			return
		}
		if memorySize <= 0 {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "MemorySize must be greater than 0")
			return
		}
		fn.MemorySize = memorySize
	}
	if raw, ok := fields["Environment"]; ok {
		if string(raw) == "null" {
			fn.Environment = nil
		} else {
			var env struct {
				Variables map[string]string `json:"Variables"`
			}
			if err := json.Unmarshal(raw, &env); err != nil {
				writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "Environment must be an object")
				return
			}
			if env.Variables == nil {
				fn.Environment = map[string]string{}
			} else {
				fn.Environment = env.Variables
			}
		}
	}
	if raw, ok := fields["Layers"]; ok {
		var layers []string
		if err := json.Unmarshal(raw, &layers); err != nil {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "Layers must be an array")
			return
		}
		if err := h.resolveLayerArns(r.Context(), layers); err != nil {
			var paramErr *invalidParamError
			if errors.As(err, &paramErr) {
				writeError(w, http.StatusBadRequest, "InvalidParameterValueException", paramErr.Error())
				return
			}
			h.Logger.Error("lambda updateFunctionConfiguration: layer validation", "error", err)
			writeError(w, http.StatusInternalServerError, "ServiceException", "failed to validate layers")
			return
		}
		fn.Layers = append([]string(nil), layers...)
	}
	if raw, ok := fields["VpcConfig"]; ok {
		vpc, err := parseVpcConfigRequest(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "VpcConfig must be an object")
			return
		}
		fn.VpcConfig = cloneVpcConfig(vpc)
	}

	fn.RevisionID = newRevisionID()
	fn.LastModified = time.Now().UTC()

	if err := h.Store.UpdateFunction(r.Context(), fn); err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function not found: %s", h.functionArn(name)))
			return
		}
		h.Logger.Error("lambda updateFunctionConfiguration: store failed", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to persist function metadata")
		return
	}

	writeJSON(w, http.StatusOK, toFunctionConfiguration(fn))
}
