package sns

import (
	"encoding/json"
	"strings"
)

// normalizeFilterPolicy accepts an empty policy or a JSON object whose values
// are arrays of exact strings. Other AWS filter operators are rejected.
func normalizeFilterPolicy(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" {
		return "", nil
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return "", invalidParameter("Invalid parameter: FilterPolicy")
	}
	for _, v := range doc {
		var list []string
		if err := json.Unmarshal(v, &list); err != nil {
			return "", invalidParameter("Unsupported subscription filter policy. Only exact string matches are supported.")
		}
	}
	return raw, nil
}

// filterAllows reports whether message attributes satisfy a stored filter policy.
// An empty policy matches every message. Keys are AND; values in one key are OR.
func filterAllows(policy string, attrs map[string]string) bool {
	policy = strings.TrimSpace(policy)
	if policy == "" || policy == "{}" {
		return true
	}
	var doc map[string][]string
	if err := json.Unmarshal([]byte(policy), &doc); err != nil {
		return false
	}
	for key, allowed := range doc {
		got, ok := attrs[key]
		if !ok {
			return false
		}
		match := false
		for _, want := range allowed {
			if want == got {
				match = true
				break
			}
		}
		if !match {
			return false
		}
	}
	return true
}
