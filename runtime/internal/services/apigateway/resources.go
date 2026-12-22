package apigateway

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

type createResourceRequest struct {
	ParentID  string `json:"parentId"`
	PathPart  string `json:"pathPart"`
}

type resourceResponse struct {
	ID              string         `json:"id"`
	ParentID        string         `json:"parentId,omitempty"`
	PathPart        string         `json:"pathPart,omitempty"`
	Path            string         `json:"path"`
	ResourceMethods map[string]any `json:"resourceMethods,omitempty"`
}

type putMethodRequest struct {
	AuthorizationType string `json:"authorizationType"`
	AuthorizerID      string `json:"authorizerId"`
	APIKeyRequired    bool   `json:"apiKeyRequired"`
}

type methodResponse struct {
	HTTPMethod        string `json:"httpMethod"`
	AuthorizationType string `json:"authorizationType"`
	AuthorizerID      string `json:"authorizerId,omitempty"`
	APIKeyRequired    bool   `json:"apiKeyRequired"`
}

type putIntegrationRequest struct {
	Type                  string `json:"type"`
	IntegrationHTTPMethod string `json:"integrationHttpMethod"`
	URI                   string `json:"uri"`
}

type integrationResponse struct {
	Type                  string `json:"type"`
	HTTPMethod            string `json:"httpMethod"`
	IntegrationHTTPMethod string `json:"integrationHttpMethod,omitempty"`
	URI                   string `json:"uri,omitempty"`
}

func (h *Handler) createResource(w http.ResponseWriter, r *http.Request, restAPIID, parentIDFromPath string) {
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
	var req createResourceRequest
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
			return
		}
	}
	req.ParentID = strings.TrimSpace(req.ParentID)
	req.PathPart = strings.TrimSpace(req.PathPart)
	if req.ParentID == "" {
		req.ParentID = strings.TrimSpace(parentIDFromPath)
	}
	if req.ParentID == "" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "parentId is required")
		return
	}
	if req.PathPart == "" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "pathPart is required")
		return
	}

	id, err := newRestAPIID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to generate resource id")
		return
	}
	resource := state.APIGatewayResource{
		ID:        id,
		RestAPIID: restAPIID,
		ParentID:  req.ParentID,
		PathPart:  req.PathPart,
	}
	if err := h.Store.CreateResource(r.Context(), resource); err != nil {
		if errors.Is(err, state.ErrResourceNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Resource identifier specified")
			return
		}
		if errors.Is(err, state.ErrResourceExists) {
			writeError(w, http.StatusConflict, "ConflictException", "Resource already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	got, err := h.Store.GetResource(r.Context(), restAPIID, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, toResourceResponse(got))
}

func (h *Handler) putMethod(w http.ResponseWriter, r *http.Request, restAPIID, resourceID, httpMethod string) {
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
	var req putMethodRequest
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
			return
		}
	}
	authType := strings.TrimSpace(req.AuthorizationType)
	if authType == "" {
		authType = "NONE"
	}
	authorizerID := strings.TrimSpace(req.AuthorizerID)
	if strings.EqualFold(authType, "CUSTOM") && authorizerID != "" {
		if _, err := h.Store.GetAuthorizer(r.Context(), restAPIID, authorizerID); err != nil {
			if errors.Is(err, state.ErrAuthorizerNotFound) {
				writeError(w, http.StatusBadRequest, "BadRequestException", "Invalid Authorizer identifier specified")
				return
			}
			writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
			return
		}
	}

	method := state.APIGatewayMethod{
		RestAPIID:         restAPIID,
		ResourceID:        resourceID,
		HTTPMethod:        httpMethod,
		AuthorizationType: authType,
		AuthorizerID:      authorizerID,
		APIKeyRequired:    req.APIKeyRequired,
	}
	if err := h.Store.PutMethod(r.Context(), method); err != nil {
		if errors.Is(err, state.ErrResourceNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Resource identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	got, err := h.Store.GetMethod(r.Context(), restAPIID, resourceID, httpMethod)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, toMethodResponse(got))
}

func (h *Handler) putIntegration(w http.ResponseWriter, r *http.Request, restAPIID, resourceID, httpMethod string) {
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
	var req putIntegrationRequest
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
			return
		}
	}
	req.Type = strings.TrimSpace(req.Type)
	req.URI = strings.TrimSpace(req.URI)
	req.IntegrationHTTPMethod = strings.TrimSpace(req.IntegrationHTTPMethod)
	if req.Type == "" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "type is required")
		return
	}
	if req.Type != "AWS_PROXY" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "unsupported integration type")
		return
	}
	if req.URI == "" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "uri is required")
		return
	}
	if req.IntegrationHTTPMethod == "" {
		req.IntegrationHTTPMethod = "POST"
	}

	integration := state.APIGatewayIntegration{
		RestAPIID:             restAPIID,
		ResourceID:            resourceID,
		HTTPMethod:            httpMethod,
		Type:                  req.Type,
		IntegrationHTTPMethod: req.IntegrationHTTPMethod,
		URI:                   req.URI,
	}
	if err := h.Store.PutIntegration(r.Context(), integration); err != nil {
		if errors.Is(err, state.ErrMethodNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Method identifier specified")
			return
		}
		if errors.Is(err, state.ErrResourceNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Resource identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	got, err := h.Store.GetIntegration(r.Context(), restAPIID, resourceID, httpMethod)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, toIntegrationResponse(got))
}

func toResourceResponse(res state.APIGatewayResource) resourceResponse {
	resp := resourceResponse{
		ID:   res.ID,
		Path: res.Path,
	}
	// AWS omits parentId and pathPart on the root resource (path "/").
	if res.Path != "/" {
		resp.ParentID = res.ParentID
		resp.PathPart = res.PathPart
	}
	return resp
}

func toMethodResponse(method state.APIGatewayMethod) methodResponse {
	resp := methodResponse{
		HTTPMethod:        method.HTTPMethod,
		AuthorizationType: method.AuthorizationType,
		APIKeyRequired:    method.APIKeyRequired,
	}
	if method.AuthorizerID != "" {
		resp.AuthorizerID = method.AuthorizerID
	}
	return resp
}

func toIntegrationResponse(integration state.APIGatewayIntegration) integrationResponse {
	return integrationResponse{
		Type:                  integration.Type,
		HTTPMethod:            integration.HTTPMethod,
		IntegrationHTTPMethod: integration.IntegrationHTTPMethod,
		URI:                   integration.URI,
	}
}
