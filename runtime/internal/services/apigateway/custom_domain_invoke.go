package apigateway

import (
	"net"
	"net/http"
	"strings"
)

func (h *Handler) tryCustomDomainInvoke(w http.ResponseWriter, r *http.Request) bool {
	if _, ok := parseInvokePath(r.URL.Path); ok {
		return false
	}
	if isAPIGatewayManagementPath(r.URL.Path) {
		return false
	}
	host := hostFromRequest(r)
	if host == "" || h.Store == nil {
		return false
	}
	restAPIID, stage, path, ok := h.Store.LookupDomainInvoke(r.Context(), host, r.URL.Path)
	if !ok {
		return false
	}
	h.invokeUserRequest(w, r, invokePathInfo{
		restAPIID:   restAPIID,
		stageName:   stage,
		requestPath: path,
	})
	return true
}

func isAPIGatewayManagementPath(path string) bool {
	path = strings.TrimRight(path, "/")
	if path == "" {
		return false
	}
	switch {
	case path == apiPrefix, strings.HasPrefix(path, apiPrefix+"/"):
		return true
	case path == v1DomainPrefix, strings.HasPrefix(path, v1DomainPrefix+"/"):
		return true
	case path == v2DomainPrefix, strings.HasPrefix(path, v2DomainPrefix+"/"):
		return true
	default:
		return false
	}
}

func hostFromRequest(r *http.Request) string {
	host := strings.TrimSpace(r.Host)
	if host == "" {
		host = strings.TrimSpace(r.Header.Get("Host"))
	}
	if host == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		return strings.ToLower(h)
	}
	return strings.ToLower(host)
}
