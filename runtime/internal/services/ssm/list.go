package ssm

import (
	"encoding/base64"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const (
	maxGetParametersNames    = 10
	maxDeleteParametersNames = 10
	minPathPageSize       = 1
	maxPathPageSize       = 10
	defaultPathPageSize   = 10
)

// NormalizePath trims and validates a GetParametersByPath path prefix.
func NormalizePath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("Path is required")
	}
	// AWS accepts "/" as the hierarchy root; do not TrimSuffix to empty.
	if path == "/" {
		return "/", nil
	}
	path = strings.TrimSuffix(path, "/")
	if err := ValidateParameterName(path); err != nil {
		return "", err
	}
	return path, nil
}

// MatchParameterByPath reports whether name is under pathPrefix.
// When recursive is false, only direct children (one path segment below prefix) match.
func MatchParameterByPath(name, pathPrefix string, recursive bool) bool {
	if pathPrefix == "/" {
		if !strings.HasPrefix(name, "/") || name == "" {
			return false
		}
		if recursive {
			return true
		}
		rest := strings.TrimPrefix(name, "/")
		return rest != "" && !strings.Contains(rest, "/")
	}
	if name == pathPrefix {
		return true
	}
	prefix := pathPrefix + "/"
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	rest := strings.TrimPrefix(name, prefix)
	if rest == "" {
		return false
	}
	if recursive {
		return true
	}
	return !strings.Contains(rest, "/")
}

// FilterNamesByPath returns names under pathPrefix in sorted order.
func FilterNamesByPath(names []string, pathPrefix string, recursive bool) []string {
	var out []string
	for _, name := range names {
		if MatchParameterByPath(name, pathPrefix, recursive) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// ParsePathPageToken decodes a Simulith NextToken to a zero-based offset.
func ParsePathPageToken(token string) (int, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return 0, nil
	}
	raw, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		return 0, fmt.Errorf("invalid NextToken")
	}
	offset, err := strconv.Atoi(string(raw))
	if err != nil || offset < 0 {
		return 0, fmt.Errorf("invalid NextToken")
	}
	return offset, nil
}

// EncodePathPageToken encodes an offset for the next GetParametersByPath page.
func EncodePathPageToken(offset int) string {
	if offset <= 0 {
		return ""
	}
	return base64.StdEncoding.EncodeToString([]byte(strconv.Itoa(offset)))
}

// PaginateNames returns a page of names and the next token (empty if no more pages).
func PaginateNames(names []string, offset, maxResults int) (page []string, nextToken string) {
	if offset >= len(names) {
		return nil, ""
	}
	end := offset + maxResults
	if end > len(names) {
		end = len(names)
	}
	page = names[offset:end]
	if end < len(names) {
		nextToken = EncodePathPageToken(end)
	}
	return page, nextToken
}

// ClampPathMaxResults applies Smithy limits for GetParametersByPath MaxResults.
func ClampPathMaxResults(maxResults int) int {
	if maxResults <= 0 {
		return defaultPathPageSize
	}
	if maxResults < minPathPageSize {
		return minPathPageSize
	}
	if maxResults > maxPathPageSize {
		return maxPathPageSize
	}
	return maxResults
}
