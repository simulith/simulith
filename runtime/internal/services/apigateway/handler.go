package apigateway

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
	"github.com/simulith/simulith/runtime/internal/state"
)

// Handler serves API Gateway REST API management requests.
type Handler struct {
	Store  state.APIGatewayStore
	Region string
	SigV4  *sigv4.Verifier
	Logger *slog.Logger
	Lambda LambdaInvoker
}

// NewHandler builds an API Gateway REST handler.
func NewHandler(logger *slog.Logger, auth config.Auth, store state.APIGatewayStore) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	region := auth.Region
	if region == "" {
		region = defaultRegion
	}
	sigv4Cfg := sigv4.Config{
		ValidateSignatures: auth.ValidateSignatures,
		AccessKeyID:        auth.AccessKeyID,
		SecretAccessKey:    auth.SecretAccessKey,
		Region:             region,
	}
	return &Handler{
		Store:  store,
		Region: region,
		SigV4:  sigv4.NewVerifier(sigv4Cfg),
		Logger: logger,
	}
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if info, ok := parseInvokePath(r.URL.Path); ok {
		h.invokeUserRequest(w, r, info)
		return
	}

	if h.tryCustomDomainInvoke(w, r) {
		return
	}

	if err := h.SigV4.Verify(r, nil, serviceName); err != nil {
		writeError(w, http.StatusForbidden, "AccessDeniedException", err.Error())
		return
	}

	if h.routeDomainRequest(w, r) {
		return
	}

	switch {
	case r.Method == http.MethodPut:
		if info, ok := isIntegrationPath(r); ok {
			h.putIntegration(w, r, info.restAPIID, info.resourceID, info.httpMethod)
			return
		}
		if info, ok := isMethodItemPath(r); ok {
			h.putMethod(w, r, info.restAPIID, info.resourceID, info.httpMethod)
			return
		}
	case r.Method == http.MethodDelete:
		if restAPIID, authorizerID, ok := isAuthorizerItemPath(r); ok {
			h.deleteAuthorizer(w, r, restAPIID, authorizerID)
			return
		}
		if restAPIID, stageName, ok := isStageItemPath(r); ok {
			h.deleteStage(w, r, restAPIID, stageName)
			return
		}
		if restAPIID, deploymentID, ok := isDeploymentItemPath(r); ok {
			h.deleteDeployment(w, r, restAPIID, deploymentID)
			return
		}
		if info, ok := isIntegrationPath(r); ok {
			h.deleteIntegration(w, r, info.restAPIID, info.resourceID, info.httpMethod)
			return
		}
		if info, ok := isMethodItemPath(r); ok {
			h.deleteMethod(w, r, info.restAPIID, info.resourceID, info.httpMethod)
			return
		}
		if restAPIID, resourceID, ok := isResourceItemPath(r); ok {
			h.deleteResource(w, r, restAPIID, resourceID)
			return
		}
		if id := isRestAPIItemPath(r); id != "" {
			h.deleteRestAPI(w, r, id)
			return
		}
	case r.Method == http.MethodPost:
		if restAPIID, ok := isDeploymentsCollectionPath(r); ok {
			h.createDeployment(w, r, restAPIID)
			return
		}
		if restAPIID, ok := isStagesCollectionPath(r); ok {
			h.createStage(w, r, restAPIID)
			return
		}
		if restAPIID, parentID, ok := isResourceCreateWithParentPath(r); ok {
			h.createResource(w, r, restAPIID, parentID)
			return
		}
		if restAPIID, ok := isResourcesCollectionPath(r); ok {
			h.createResource(w, r, restAPIID, "")
			return
		}
		if restAPIID, ok := isAuthorizersCollectionPath(r); ok {
			h.createAuthorizer(w, r, restAPIID)
			return
		}
		if isRestAPIsCollectionPath(r) {
			h.createRestAPI(w, r)
			return
		}
	case r.Method == http.MethodGet:
		if restAPIID, ok := isResourcesCollectionPath(r); ok {
			h.getResources(w, r, restAPIID)
			return
		}
		if restAPIID, resourceID, ok := isResourceItemPath(r); ok {
			h.getResource(w, r, restAPIID, resourceID)
			return
		}
		if info, ok := isIntegrationPath(r); ok {
			h.getIntegration(w, r, info.restAPIID, info.resourceID, info.httpMethod)
			return
		}
		if info, ok := isMethodItemPath(r); ok {
			h.getMethod(w, r, info.restAPIID, info.resourceID, info.httpMethod)
			return
		}
		if restAPIID, deploymentID, ok := isDeploymentItemPath(r); ok {
			h.getDeployment(w, r, restAPIID, deploymentID)
			return
		}
		if restAPIID, stageName, ok := isStageItemPath(r); ok {
			h.getStage(w, r, restAPIID, stageName)
			return
		}
		if restAPIID, authorizerID, ok := isAuthorizerItemPath(r); ok {
			h.getAuthorizer(w, r, restAPIID, authorizerID)
			return
		}
		if isRestAPIsCollectionPath(r) {
			h.getRestAPIs(w, r)
			return
		}
		if id := isRestAPIItemPath(r); id != "" {
			h.getRestAPI(w, r, id)
			return
		}
	}
	writeError(w, http.StatusNotImplemented, "NotImplemented", "API Gateway operation not implemented")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, errType, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"__type":  errType,
		"message": message,
	})
}
