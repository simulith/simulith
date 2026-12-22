package sigv4

import (
	"net/http"
	"strings"
)

// ServiceFromAuthorization returns the AWS service name from a SigV4 Authorization header.
func ServiceFromAuthorization(r *http.Request) (string, bool) {
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if authHeader == "" {
		return "", false
	}
	parsed, err := parseAuthorization(authHeader)
	if err != nil {
		return "", false
	}
	if parsed.Service == "" {
		return "", false
	}
	return parsed.Service, true
}
