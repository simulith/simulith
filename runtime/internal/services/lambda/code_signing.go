package lambda

import (
	"net/http"
	"strings"
)

func isCodeSigningConfigPath(r *http.Request) string {
	if r.Method != http.MethodGet {
		return ""
	}
	prefix := "/2020-06-30/functions/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		return ""
	}
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) != 2 || parts[1] != "code-signing-config" || parts[0] == "" {
		return ""
	}
	return parts[0]
}

func (h *Handler) getFunctionCodeSigningConfig(w http.ResponseWriter, r *http.Request, functionName string) {
	if _, err := h.Store.GetFunction(r.Context(), functionName); err != nil {
		writeError(w, http.StatusNotFound, "ResourceNotFoundException", "Function not found: "+functionName)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"FunctionName": functionName,
	})
}
