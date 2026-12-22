package lambda

import (
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
)

// Handles implements the interface checked by protocol.RootHandler.
func (h *Handler) Handles(r *http.Request) bool {
	return IsLambdaRequest(r)
}

// IsLambdaRequest reports whether r is destined for the Lambda REST API.
// Detection uses SigV4 service name "lambda" or path prefixes /2015-03-31/ or /2021-10-31/.
func IsLambdaRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if svc, ok := sigv4.ServiceFromAuthorization(r); ok && svc == serviceName {
		return true
	}
	if strings.HasPrefix(r.URL.Path, apiPrefix+"/") {
		return true
	}
	if strings.HasPrefix(r.URL.Path, "/2020-06-30/functions/") {
		return true
	}
	if strings.HasPrefix(r.URL.Path, functionURLAPIPrefix+"/") {
		return true
	}
	return strings.HasPrefix(r.URL.Path, layerAPIPrefix+"/")
}

// functionNameFromPath extracts the function name from paths like
// /2015-03-31/functions/{name} and /2015-03-31/functions/{name}/...
// Returns "" when the path does not match.
func functionNameFromPath(path string) string {
	prefix := apiPrefix + "/functions/"
	if !strings.HasPrefix(path, prefix) {
		return ""
	}
	rest := strings.TrimPrefix(path, prefix)
	// Trim any sub-resource (e.g. /invocations, /code)
	if idx := strings.Index(rest, "/"); idx >= 0 {
		rest = rest[:idx]
	}
	return rest
}

// isFunctionsCollectionPath returns true for GET/POST /2015-03-31/functions
// (no trailing function name).
func isFunctionsCollectionPath(r *http.Request) bool {
	p := strings.TrimRight(r.URL.Path, "/")
	return p == apiPrefix+"/functions"
}

// isFunctionItemPath returns the function name for GET/DELETE on /functions/{name} only.
func isFunctionItemPath(r *http.Request) string {
	name := functionNameFromPath(r.URL.Path)
	if name == "" {
		return ""
	}
	suffix := strings.TrimPrefix(r.URL.Path, apiPrefix+"/functions/"+name)
	if suffix != "" && suffix != "/" {
		return ""
	}
	return name
}

// isInvokePath returns the function name for POST …/functions/{name}/invocations.
func isInvokePath(r *http.Request) string {
	if r.Method != http.MethodPost {
		return ""
	}
	name := functionNameFromPath(r.URL.Path)
	if name == "" {
		return ""
	}
	expected := apiPrefix + "/functions/" + name + "/invocations"
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return ""
	}
	return name
}

// isUpdateCodePath returns the function name for PUT …/functions/{name}/code.
func isUpdateCodePath(r *http.Request) string {
	if r.Method != http.MethodPut {
		return ""
	}
	name := functionNameFromPath(r.URL.Path)
	if name == "" {
		return ""
	}
	expected := apiPrefix + "/functions/" + name + "/code"
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return ""
	}
	return name
}

// isUpdateConfigurationPath returns the function name for PUT …/functions/{name}/configuration.
func isUpdateConfigurationPath(r *http.Request) string {
	if r.Method != http.MethodPut {
		return ""
	}
	name := functionNameFromPath(r.URL.Path)
	if name == "" {
		return ""
	}
	expected := apiPrefix + "/functions/" + name + "/configuration"
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return ""
	}
	return name
}

// isFunctionConfigurationPath returns the function name for GET …/functions/{name}/configuration.
func isFunctionConfigurationPath(r *http.Request) string {
	if r.Method != http.MethodGet {
		return ""
	}
	name := functionNameFromPath(r.URL.Path)
	if name == "" {
		return ""
	}
	expected := apiPrefix + "/functions/" + name + "/configuration"
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return ""
	}
	return name
}

// isListVersionsPath returns the function name for GET …/functions/{name}/versions.
func isListVersionsPath(r *http.Request) string {
	if r.Method != http.MethodGet {
		return ""
	}
	name := functionNameFromPath(r.URL.Path)
	if name == "" {
		return ""
	}
	expected := apiPrefix + "/functions/" + name + "/versions"
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return ""
	}
	return name
}

// isESMCollectionPath is true for /2015-03-31/event-source-mappings.
func isESMCollectionPath(r *http.Request) bool {
	p := strings.TrimRight(r.URL.Path, "/")
	return p == apiPrefix+"/event-source-mappings"
}

// isESMItemPath returns UUID for /2015-03-31/event-source-mappings/{uuid}.
func isESMItemPath(r *http.Request) string {
	prefix := apiPrefix + "/event-source-mappings/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		return ""
	}
	uuid := strings.TrimPrefix(r.URL.Path, prefix)
	if idx := strings.Index(uuid, "/"); idx >= 0 {
		uuid = uuid[:idx]
	}
	uuid = strings.TrimRight(uuid, "/")
	if uuid == "" {
		return ""
	}
	return uuid
}

func isAddPolicyPath(r *http.Request) string {
	if r.Method != http.MethodPost {
		return ""
	}
	name := functionNameFromPath(r.URL.Path)
	if name == "" {
		return ""
	}
	expected := apiPrefix + "/functions/" + name + "/policy"
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return ""
	}
	return name
}

func isRemovePolicyPath(r *http.Request) (functionName, statementID string, ok bool) {
	if r.Method != http.MethodDelete {
		return "", "", false
	}
	prefix := apiPrefix + "/functions/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) != 3 || parts[1] != "policy" || parts[0] == "" || parts[2] == "" {
		return "", "", false
	}
	return parts[0], parts[2], true
}

func isPermissionCollectionPath(r *http.Request) string {
	if r.Method != http.MethodPost {
		return ""
	}
	name := functionNameFromPath(r.URL.Path)
	if name == "" {
		return ""
	}
	expected := apiPrefix + "/functions/" + name + "/permissions"
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return ""
	}
	return name
}

func isPermissionItemPath(r *http.Request) (functionName, statementID string, ok bool) {
	if r.Method != http.MethodDelete {
		return "", "", false
	}
	prefix := apiPrefix + "/functions/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) != 3 || parts[1] != "permissions" || parts[0] == "" || parts[2] == "" {
		return "", "", false
	}
	return parts[0], parts[2], true
}

func isFunctionPolicyPath(r *http.Request) string {
	if r.Method != http.MethodGet {
		return ""
	}
	name := functionNameFromPath(r.URL.Path)
	if name == "" {
		return ""
	}
	expected := apiPrefix + "/functions/" + name + "/policy"
	if strings.TrimRight(r.URL.Path, "/") != expected {
		return ""
	}
	return name
}
