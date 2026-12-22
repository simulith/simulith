package eventbridge

import (
	"encoding/json"
	"fmt"
	"strings"
)

// matchesEventPattern reports whether an event matches an EventBridge event pattern JSON string.
// Supported subset: top-level source, detail-type, and nested detail object with exact string matches.
func matchesEventPattern(patternJSON, source, detailType string, detail map[string]any) (bool, error) {
	patternJSON = strings.TrimSpace(patternJSON)
	if patternJSON == "" {
		return false, nil
	}
	var pattern map[string]any
	if err := json.Unmarshal([]byte(patternJSON), &pattern); err != nil {
		return false, fmt.Errorf("invalid event pattern: %w", err)
	}
	for key, want := range pattern {
		switch key {
		case "source":
			if !patternValueMatches(want, source) {
				return false, nil
			}
		case "detail-type":
			if !patternValueMatches(want, detailType) {
				return false, nil
			}
		case "detail":
			detailPattern, ok := want.(map[string]any)
			if !ok {
				return false, fmt.Errorf("invalid detail pattern")
			}
			if detail == nil {
				detail = map[string]any{}
			}
			for dk, dv := range detailPattern {
				val, ok := detail[dk]
				if !ok {
					return false, nil
				}
				if !patternValueMatches(dv, fmt.Sprint(val)) {
					return false, nil
				}
			}
		default:
			return false, fmt.Errorf("unsupported pattern key %q", key)
		}
	}
	return true, nil
}

func patternValueMatches(want any, actual string) bool {
	switch v := want.(type) {
	case string:
		return actual == v
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == actual {
				return true
			}
		}
		return false
	default:
		return false
	}
}
