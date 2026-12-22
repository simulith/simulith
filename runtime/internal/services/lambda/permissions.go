package lambda

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

type addPermissionRequest struct {
	StatementID string `json:"StatementId"`
	Action      string `json:"Action"`
	Principal   string `json:"Principal"`
	SourceArn   string `json:"SourceArn"`
}

type addPermissionResponse struct {
	Statement string `json:"Statement"`
}

type getPolicyResponse struct {
	Policy     string `json:"Policy"`
	RevisionID string `json:"RevisionId"`
}

func lambdaFunctionARN(region, functionName string) string {
	return fmt.Sprintf("arn:aws:lambda:%s:%s:function:%s", region, defaultAccountID, functionName)
}

func (h *Handler) permissionStatement(functionName, statementID, action, principal, sourceArn string) map[string]any {
	region := h.Region
	if region == "" {
		region = defaultRegion
	}
	stmt := map[string]any{
		"Sid":    statementID,
		"Effect": "Allow",
		"Action": action,
		"Principal": map[string]string{
			"Service": principal,
		},
		"Resource": lambdaFunctionARN(region, functionName),
	}
	if sourceArn != "" {
		stmt["Condition"] = map[string]any{
			"ArnLike": map[string]string{
				"AWS:SourceArn": sourceArn,
			},
		}
	}
	return stmt
}

func (h *Handler) addPermission(w http.ResponseWriter, r *http.Request, functionName string) {
	if _, err := h.Store.GetFunction(r.Context(), functionName); err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException", "Function not found: "+functionName)
			return
		}
		writeError(w, http.StatusInternalServerError, "ServiceException", err.Error())
		return
	}

	statementID := strings.TrimSpace(r.URL.Query().Get("StatementId"))
	action := strings.TrimSpace(r.URL.Query().Get("Action"))
	principal := strings.TrimSpace(r.URL.Query().Get("Principal"))
	sourceArn := strings.TrimSpace(r.URL.Query().Get("SourceArn"))

	if statementID == "" && action == "" && principal == "" {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "unable to read request body")
			return
		}
		if len(body) > 0 {
			var req addPermissionRequest
			if err := json.Unmarshal(body, &req); err != nil {
				writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "invalid request body")
				return
			}
			statementID = strings.TrimSpace(req.StatementID)
			action = strings.TrimSpace(req.Action)
			principal = strings.TrimSpace(req.Principal)
			sourceArn = strings.TrimSpace(req.SourceArn)
		}
	}

	if statementID == "" || action == "" || principal == "" {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "StatementId, Action, and Principal are required")
		return
	}

	perm := state.LambdaPermission{
		FunctionName: functionName,
		StatementID:  statementID,
		Action:       action,
		Principal:    principal,
		SourceArn:    sourceArn,
	}
	if err := h.Store.PutPermission(r.Context(), perm); err != nil {
		writeError(w, http.StatusInternalServerError, "ServiceException", err.Error())
		return
	}
	stmtJSON, err := json.Marshal(h.permissionStatement(functionName, statementID, action, principal, sourceArn))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ServiceException", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, addPermissionResponse{Statement: string(stmtJSON)})
}

func (h *Handler) removePermission(w http.ResponseWriter, r *http.Request, functionName, statementID string) {
	if err := h.Store.DeletePermission(r.Context(), functionName, statementID); err != nil {
		if errors.Is(err, state.ErrPermissionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException", "Statement "+statementID+" is not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "ServiceException", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) getFunctionPolicy(w http.ResponseWriter, r *http.Request, functionName string) {
	if _, err := h.Store.GetFunction(r.Context(), functionName); err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException", "Function not found: "+functionName)
			return
		}
		writeError(w, http.StatusInternalServerError, "ServiceException", err.Error())
		return
	}
	perms, err := h.Store.ListPermissions(r.Context(), functionName)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ServiceException", err.Error())
		return
	}
	statements := make([]map[string]any, 0, len(perms))
	for _, p := range perms {
		statements = append(statements, h.permissionStatement(functionName, p.StatementID, p.Action, p.Principal, p.SourceArn))
	}
	policyDoc := map[string]any{
		"Version":   "2012-10-17",
		"Statement": statements,
	}
	policyJSON, err := json.Marshal(policyDoc)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ServiceException", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, getPolicyResponse{
		Policy:     string(policyJSON),
		RevisionID: "simulith-local",
	})
}
