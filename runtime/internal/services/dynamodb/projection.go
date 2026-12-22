package dynamodb

import (
	"encoding/json"
	"fmt"
	"strings"
)

func parseProjectionExpression(expr string, ctx expressionContext) ([]string, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, fmt.Errorf("ProjectionExpression must not be empty")
	}
	parts := strings.Split(expr, ",")
	names := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("ProjectionExpression contains an empty attribute name")
		}
		name, err := ctx.resolveAttr(part)
		if err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, nil
}

func projectAttributes(attrs map[string]json.RawMessage, projectNames []string) map[string]json.RawMessage {
	if len(projectNames) == 0 {
		return attrs
	}
	out := make(map[string]json.RawMessage, len(projectNames))
	for _, name := range projectNames {
		if raw, ok := attrs[name]; ok {
			out[name] = raw
		}
	}
	return out
}

func itemMapFromStoredJSON(itemJSON []byte, projectNames []string) (map[string]any, error) {
	var attrs map[string]json.RawMessage
	if err := json.Unmarshal(itemJSON, &attrs); err != nil {
		return nil, fmt.Errorf("corrupt item data")
	}
	if len(projectNames) > 0 {
		attrs = projectAttributes(attrs, projectNames)
	}
	return rawMessageMapToAny(attrs), nil
}

func parseOptionalProjectionExpression(expr string, names map[string]string) ([]string, error) {
	if strings.TrimSpace(expr) == "" {
		return nil, nil
	}
	ctx := newExpressionContext(names, nil)
	return parseProjectionExpression(expr, ctx)
}
