package apigateway

import (
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
)

// Handles implements the interface checked by protocol.RootHandler.
func (h *Handler) Handles(r *http.Request) bool {
	if IsAPIGatewayRequest(r) {
		return true
	}
	if h != nil && h.Store != nil && !isAPIGatewayManagementPath(r.URL.Path) {
		host := hostFromRequest(r)
		if host != "" {
			if _, _, _, ok := h.Store.LookupDomainInvoke(r.Context(), host, r.URL.Path); ok {
				return true
			}
		}
	}
	return false
}

// IsAPIGatewayRequest reports whether r is destined for API Gateway (management or invoke).
func IsAPIGatewayRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if _, ok := parseInvokePath(r.URL.Path); ok {
		return true
	}
	if strings.HasPrefix(r.URL.Path, v2DomainPrefix) || strings.HasPrefix(r.URL.Path, v1DomainPrefix) {
		return true
	}
	if svc, ok := sigv4.ServiceFromAuthorization(r); ok && svc == serviceName {
		return true
	}
	return strings.HasPrefix(r.URL.Path, apiPrefix)
}

func isRestAPIsCollectionPath(r *http.Request) bool {
	return strings.TrimRight(r.URL.Path, "/") == apiPrefix
}

func restAPIIDFromPath(path string) string {
	prefix := apiPrefix + "/"
	if !strings.HasPrefix(path, prefix) {
		return ""
	}
	id := strings.TrimPrefix(path, prefix)
	if idx := strings.Index(id, "/"); idx >= 0 {
		id = id[:idx]
	}
	id = strings.TrimRight(id, "/")
	return id
}

func isRestAPIItemPath(r *http.Request) string {
	if isRestAPIsCollectionPath(r) {
		return ""
	}
	id := restAPIIDFromPath(r.URL.Path)
	if id == "" {
		return ""
	}
	expected := apiPrefix + "/" + id
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return ""
	}
	return id
}

func isResourcesCollectionPath(r *http.Request) (restAPIID string, ok bool) {
	id := restAPIIDFromPath(r.URL.Path)
	if id == "" {
		return "", false
	}
	expected := apiPrefix + "/" + id + "/resources"
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return "", false
	}
	return id, true
}

// isResourceCreateWithParentPath matches POST /restapis/{apiId}/resources/{parentId} (AWS SDK shape).
func isResourceCreateWithParentPath(r *http.Request) (restAPIID, parentID string, ok bool) {
	if r.Method != http.MethodPost {
		return "", "", false
	}
	prefix := apiPrefix + "/"
	path := strings.TrimRight(r.URL.Path, "/")
	if !strings.HasPrefix(path, prefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(path, prefix)
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || parts[1] != "resources" {
		return "", "", false
	}
	if parts[0] == "" || parts[2] == "" {
		return "", "", false
	}
	return parts[0], parts[2], true
}

type methodPathInfo struct {
	restAPIID  string
	resourceID string
	httpMethod string
}

func parseMethodPath(path string) (methodPathInfo, bool) {
	prefix := apiPrefix + "/"
	if !strings.HasPrefix(path, prefix) {
		return methodPathInfo{}, false
	}
	rest := strings.TrimPrefix(path, prefix)
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	// {apiId}/resources/{resourceId}/methods/{httpMethod}[/integration]
	if len(parts) != 5 && len(parts) != 6 {
		return methodPathInfo{}, false
	}
	if parts[1] != "resources" || parts[3] != "methods" {
		return methodPathInfo{}, false
	}
	if len(parts) == 6 && parts[5] != "integration" {
		return methodPathInfo{}, false
	}
	return methodPathInfo{
		restAPIID:  parts[0],
		resourceID: parts[2],
		httpMethod: parts[4],
	}, true
}

func isIntegrationPath(r *http.Request) (methodPathInfo, bool) {
	info, ok := parseMethodPath(r.URL.Path)
	if !ok {
		return methodPathInfo{}, false
	}
	expected := apiPrefix + "/" + info.restAPIID + "/resources/" + info.resourceID + "/methods/" + info.httpMethod + "/integration"
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return methodPathInfo{}, false
	}
	return info, true
}

func isMethodItemPath(r *http.Request) (methodPathInfo, bool) {
	info, ok := parseMethodPath(r.URL.Path)
	if !ok {
		return methodPathInfo{}, false
	}
	expected := apiPrefix + "/" + info.restAPIID + "/resources/" + info.resourceID + "/methods/" + info.httpMethod
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return methodPathInfo{}, false
	}
	return info, true
}

type invokePathInfo struct {
	restAPIID   string
	stageName   string
	requestPath string
}

func parseInvokePath(path string) (invokePathInfo, bool) {
	prefix := apiPrefix + "/"
	if !strings.HasPrefix(path, prefix) {
		return invokePathInfo{}, false
	}
	rest := strings.TrimPrefix(path, prefix)
	idx := strings.Index(rest, "/")
	if idx < 0 {
		return invokePathInfo{}, false
	}
	apiID := rest[:idx]
	rest = rest[idx+1:]
	idx = strings.Index(rest, "/")
	if idx < 0 {
		return invokePathInfo{}, false
	}
	stageName := rest[:idx]
	rest = rest[idx+1:]
	if rest != "_user_request_" && !strings.HasPrefix(rest, "_user_request_/") {
		return invokePathInfo{}, false
	}
	reqPath := "/"
	if strings.HasPrefix(rest, "_user_request_/") {
		reqPath = "/" + strings.TrimPrefix(rest, "_user_request_/")
	}
	return invokePathInfo{
		restAPIID:   apiID,
		stageName:   stageName,
		requestPath: reqPath,
	}, true
}

func isDeploymentsCollectionPath(r *http.Request) (restAPIID string, ok bool) {
	id := restAPIIDFromPath(r.URL.Path)
	if id == "" {
		return "", false
	}
	expected := apiPrefix + "/" + id + "/deployments"
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return "", false
	}
	return id, true
}

func isStagesCollectionPath(r *http.Request) (restAPIID string, ok bool) {
	id := restAPIIDFromPath(r.URL.Path)
	if id == "" {
		return "", false
	}
	expected := apiPrefix + "/" + id + "/stages"
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return "", false
	}
	return id, true
}

func isResourceItemPath(r *http.Request) (restAPIID, resourceID string, ok bool) {
	prefix := apiPrefix + "/"
	path := strings.TrimRight(r.URL.Path, "/")
	if !strings.HasPrefix(path, prefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(path, prefix)
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || parts[1] != "resources" || parts[0] == "" || parts[2] == "" {
		return "", "", false
	}
	return parts[0], parts[2], true
}

func isDeploymentItemPath(r *http.Request) (restAPIID, deploymentID string, ok bool) {
	prefix := apiPrefix + "/"
	path := strings.TrimRight(r.URL.Path, "/")
	if !strings.HasPrefix(path, prefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(path, prefix)
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || parts[1] != "deployments" || parts[0] == "" || parts[2] == "" {
		return "", "", false
	}
	return parts[0], parts[2], true
}

func isStageItemPath(r *http.Request) (restAPIID, stageName string, ok bool) {
	prefix := apiPrefix + "/"
	path := strings.TrimRight(r.URL.Path, "/")
	if !strings.HasPrefix(path, prefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(path, prefix)
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || parts[1] != "stages" || parts[0] == "" || parts[2] == "" {
		return "", "", false
	}
	return parts[0], parts[2], true
}

func isAuthorizersCollectionPath(r *http.Request) (restAPIID string, ok bool) {
	id := restAPIIDFromPath(r.URL.Path)
	if id == "" {
		return "", false
	}
	expected := apiPrefix + "/" + id + "/authorizers"
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return "", false
	}
	return id, true
}

func isAuthorizerItemPath(r *http.Request) (restAPIID, authorizerID string, ok bool) {
	prefix := apiPrefix + "/"
	path := strings.TrimRight(r.URL.Path, "/")
	if !strings.HasPrefix(path, prefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(path, prefix)
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || parts[1] != "authorizers" || parts[0] == "" || parts[2] == "" {
		return "", "", false
	}
	return parts[0], parts[2], true
}
