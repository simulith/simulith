package lambda

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
	"github.com/simulith/simulith/runtime/internal/state"
)

type createFunctionURLRequest struct {
	AuthType string `json:"AuthType"`
}

type functionURLConfigResponse struct {
	FunctionURL  string `json:"FunctionUrl"`
	FunctionArn  string `json:"FunctionArn"`
	AuthType     string `json:"AuthType"`
	CreationTime string `json:"CreationTime"`
}

func newFunctionURLID() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func (h *Handler) functionURLInvokeURL(r *http.Request, functionName string) string {
	if r != nil && strings.TrimSpace(r.Host) != "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		return fmt.Sprintf("%s://%s%s/functions/%s/url", scheme, r.Host, functionURLAPIPrefix, functionName)
	}
	port := h.Port
	if port == "" {
		port = "4566"
	}
	return fmt.Sprintf("http://localhost:%s%s/functions/%s/url", port, functionURLAPIPrefix, functionName)
}

func toFunctionURLConfig(fn state.LambdaFunction, url state.LambdaFunctionURL, invokeURL string) functionURLConfigResponse {
	return functionURLConfigResponse{
		FunctionURL:  invokeURL,
		FunctionArn:  fn.FunctionArn,
		AuthType:     url.AuthType,
		CreationTime: formatLambdaTimestamp(url.CreatedAt),
	}
}

func isCreateFunctionURLBody(body []byte) bool {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return false
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return false
	}
	_, ok := raw["AuthType"]
	return ok
}

func functionURLPathName(r *http.Request) string {
	prefix := functionURLAPIPrefix + "/functions/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		return ""
	}
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	idx := strings.Index(rest, "/")
	if idx < 0 {
		return ""
	}
	name := rest[:idx]
	suffix := rest[idx:]
	if strings.TrimRight(suffix, "/") != "/url" {
		return ""
	}
	if name == "" {
		return ""
	}
	return name
}

func isFunctionURLManagementGet(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if strings.TrimSpace(r.Header.Get("Authorization")) != "" {
		return true
	}
	if svc, ok := sigv4.ServiceFromAuthorization(r); ok && svc == serviceName {
		return true
	}
	return false
}

func (h *Handler) serveFunctionURLPath(w http.ResponseWriter, r *http.Request, name string) bool {
	switch r.Method {
	case http.MethodDelete:
		if err := h.SigV4.Verify(r, nil, serviceName); err != nil {
			writeError(w, http.StatusForbidden, "AccessDeniedException", err.Error())
			return true
		}
		h.deleteFunctionURLConfig(w, r, name)
		return true
	case http.MethodPost:
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "failed to read request body")
			return true
		}
		if isCreateFunctionURLBody(body) {
			if err := h.SigV4.Verify(r, body, serviceName); err != nil {
				writeError(w, http.StatusForbidden, "AccessDeniedException", err.Error())
				return true
			}
			h.createFunctionURLConfig(w, r, name, body)
			return true
		}
		h.invokeFunctionURL(w, r, name, body)
		return true
	case http.MethodGet:
		if isFunctionURLManagementGet(r) {
			if err := h.SigV4.Verify(r, nil, serviceName); err != nil {
				writeError(w, http.StatusForbidden, "AccessDeniedException", err.Error())
				return true
			}
			h.getFunctionURLConfig(w, r, name)
			return true
		}
		h.invokeFunctionURL(w, r, name, []byte("{}"))
		return true
	default:
		return false
	}
}

func (h *Handler) createFunctionURLConfig(w http.ResponseWriter, r *http.Request, name string, body []byte) {
	var req createFunctionURLRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "invalid JSON")
		return
	}
	authType := strings.TrimSpace(req.AuthType)
	if authType == "" {
		authType = functionURLAuthNone
	}
	switch authType {
	case functionURLAuthNone, functionURLAuthAWSIAM:
	default:
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException",
			fmt.Sprintf("Unsupported AuthType: %s", authType))
		return
	}

	fn, err := h.Store.GetFunction(r.Context(), name)
	if err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function not found: %s", h.functionArn(name)))
			return
		}
		h.Logger.Error("lambda createFunctionURL: get function", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to create function url")
		return
	}

	if _, err := h.Store.GetFunctionURL(r.Context(), name); err == nil {
		writeError(w, http.StatusConflict, "ResourceConflictException",
			fmt.Sprintf("Function URL already exists for function: %s", h.functionArn(name)))
		return
	} else if !errors.Is(err, state.ErrFunctionURLNotFound) {
		h.Logger.Error("lambda createFunctionURL: existence check", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to create function url")
		return
	}

	url := state.LambdaFunctionURL{
		FunctionName: parseFunctionName(name),
		URLID:        newFunctionURLID(),
		AuthType:     authType,
		CreatedAt:    time.Now().UTC(),
	}
	if err := h.Store.CreateFunctionURL(r.Context(), url); err != nil {
		if errors.Is(err, state.ErrFunctionURLExists) {
			writeError(w, http.StatusConflict, "ResourceConflictException",
				fmt.Sprintf("Function URL already exists for function: %s", h.functionArn(name)))
			return
		}
		h.Logger.Error("lambda createFunctionURL: store failed", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to create function url")
		return
	}

	writeJSON(w, http.StatusCreated, toFunctionURLConfig(fn, url, h.functionURLInvokeURL(r, fn.FunctionName)))
}

func (h *Handler) getFunctionURLConfig(w http.ResponseWriter, r *http.Request, name string) {
	fn, err := h.Store.GetFunction(r.Context(), name)
	if err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function not found: %s", h.functionArn(name)))
			return
		}
		h.Logger.Error("lambda getFunctionURL: get function", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to get function url")
		return
	}

	url, err := h.Store.GetFunctionURL(r.Context(), name)
	if err != nil {
		if errors.Is(err, state.ErrFunctionURLNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function URL not found for function: %s", h.functionArn(name)))
			return
		}
		h.Logger.Error("lambda getFunctionURL: store failed", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to get function url")
		return
	}

	writeJSON(w, http.StatusOK, toFunctionURLConfig(fn, url, h.functionURLInvokeURL(r, fn.FunctionName)))
}

func (h *Handler) deleteFunctionURLConfig(w http.ResponseWriter, r *http.Request, name string) {
	if err := h.Store.DeleteFunctionURL(r.Context(), name); err != nil {
		if errors.Is(err, state.ErrFunctionURLNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function URL not found for function: %s", h.functionArn(name)))
			return
		}
		h.Logger.Error("lambda deleteFunctionURL: store failed", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to delete function url")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) invokeFunctionURL(w http.ResponseWriter, r *http.Request, name string, body []byte) {
	urlCfg, err := h.Store.GetFunctionURL(r.Context(), name)
	if err != nil {
		if errors.Is(err, state.ErrFunctionURLNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function URL not configured for function: %s", h.functionArn(name)))
			return
		}
		h.Logger.Error("lambda invokeFunctionURL: get url config", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "invoke failed")
		return
	}
	if urlCfg.AuthType == functionURLAuthAWSIAM {
		if err := h.SigV4.Verify(r, body, serviceName); err != nil {
			writeError(w, http.StatusForbidden, "AccessDeniedException", err.Error())
			return
		}
	}

	eventPayload, err := readEventPayload(bytes.NewReader(body))
	if err != nil {
		writeError(w, http.StatusBadRequest, "InvalidRequestContentException", err.Error())
		return
	}

	outcome, err := h.InvokeSync(r.Context(), name, eventPayload)
	if err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function not found: %s", h.functionArn(name)))
			return
		}
		var paramErr *invalidParamError
		if errors.As(err, &paramErr) {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", paramErr.Error())
			return
		}
		h.Logger.Error("lambda invokeFunctionURL: run failed", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "invoke failed")
		return
	}

	status := http.StatusOK
	if outcome.statusCode > 0 {
		status = outcome.statusCode
	}
	if outcome.functionErr != "" {
		status = http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(outcome.payload)
}
