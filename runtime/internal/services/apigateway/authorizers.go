package apigateway

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

type createAuthorizerRequest struct {
	Name                         string `json:"name"`
	Type                         string `json:"type"`
	AuthorizerURI                string `json:"authorizerUri"`
	IdentitySource               string `json:"identitySource"`
	AuthorizerResultTTLInSeconds int    `json:"authorizerResultTtlInSeconds"`
}

type authorizerResponse struct {
	ID                           string `json:"id"`
	Name                         string `json:"name"`
	Type                         string `json:"type"`
	AuthorizerURI                string `json:"authorizerUri"`
	IdentitySource               string `json:"identitySource,omitempty"`
	AuthorizerResultTTLInSeconds int    `json:"authorizerResultTtlInSeconds,omitempty"`
}

func (h *Handler) createAuthorizer(w http.ResponseWriter, r *http.Request, restAPIID string) {
	if _, err := h.Store.GetRestAPI(r.Context(), restAPIID); err != nil {
		if errors.Is(err, state.ErrRestAPINotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Rest API identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BadRequestException", "unable to read request body")
		return
	}
	var req createAuthorizerRequest
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
			return
		}
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Type = strings.TrimSpace(req.Type)
	req.AuthorizerURI = strings.TrimSpace(req.AuthorizerURI)
	req.IdentitySource = strings.TrimSpace(req.IdentitySource)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "name is required")
		return
	}
	if req.Type == "" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "type is required")
		return
	}
	authorizerType := strings.ToUpper(req.Type)
	if authorizerType != "REQUEST" && authorizerType != "TOKEN" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "unsupported authorizer type")
		return
	}
	if req.AuthorizerURI == "" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "authorizerUri is required")
		return
	}
	if authorizerType == "REQUEST" && req.IdentitySource == "" {
		req.IdentitySource = "method.request.header.Authorization"
	}
	if authorizerType == "TOKEN" && req.IdentitySource == "" {
		req.IdentitySource = "method.request.header.Authorization"
	}

	id, err := newRestAPIID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to generate authorizer id")
		return
	}
	authorizer := state.APIGatewayAuthorizer{
		ID:                           id,
		RestAPIID:                    restAPIID,
		Name:                         req.Name,
		Type:                         authorizerType,
		AuthorizerURI:                req.AuthorizerURI,
		IdentitySource:               req.IdentitySource,
		AuthorizerResultTTLInSeconds: req.AuthorizerResultTTLInSeconds,
	}
	if err := h.Store.CreateAuthorizer(r.Context(), authorizer); err != nil {
		if errors.Is(err, state.ErrAuthorizerExists) {
			writeError(w, http.StatusConflict, "ConflictException", "Authorizer already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	got, err := h.Store.GetAuthorizer(r.Context(), restAPIID, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, toAuthorizerResponse(got))
}

func (h *Handler) getAuthorizer(w http.ResponseWriter, r *http.Request, restAPIID, authorizerID string) {
	got, err := h.Store.GetAuthorizer(r.Context(), restAPIID, authorizerID)
	if err != nil {
		if errors.Is(err, state.ErrAuthorizerNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Authorizer identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toAuthorizerResponse(got))
}

func (h *Handler) deleteAuthorizer(w http.ResponseWriter, r *http.Request, restAPIID, authorizerID string) {
	if err := h.Store.DeleteAuthorizer(r.Context(), restAPIID, authorizerID); err != nil {
		if errors.Is(err, state.ErrAuthorizerNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Authorizer identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func toAuthorizerResponse(authorizer state.APIGatewayAuthorizer) authorizerResponse {
	return authorizerResponse{
		ID:                           authorizer.ID,
		Name:                         authorizer.Name,
		Type:                         authorizer.Type,
		AuthorizerURI:                authorizer.AuthorizerURI,
		IdentitySource:               authorizer.IdentitySource,
		AuthorizerResultTTLInSeconds: authorizer.AuthorizerResultTTLInSeconds,
	}
}
