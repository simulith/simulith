package schemas

import (
	"encoding/json"
)

func inferJSONSchemaDraft4(detail map[string]any) (string, error) {
	props := map[string]any{}
	for k, v := range detail {
		props[k] = jsonTypeSchema(v)
	}
	doc := map[string]any{
		"$schema":    "http://json-schema.org/draft-04/schema#",
		"type":       "object",
		"properties": props,
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func mergeJSONSchemaDraft4(existing string, detail map[string]any) (string, error) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(existing), &doc); err != nil {
		return inferJSONSchemaDraft4(detail)
	}
	props, _ := doc["properties"].(map[string]any)
	if props == nil {
		props = map[string]any{}
	}
	for k, v := range detail {
		if _, ok := props[k]; !ok {
			props[k] = jsonTypeSchema(v)
		}
	}
	doc["properties"] = props
	b, err := json.Marshal(doc)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func jsonTypeSchema(v any) map[string]any {
	switch x := v.(type) {
	case bool:
		_ = x
		return map[string]any{"type": "boolean"}
	case float64:
		_ = x
		return map[string]any{"type": "number"}
	case string:
		return map[string]any{"type": "string"}
	case []any:
		return map[string]any{"type": "array"}
	case map[string]any:
		nested := map[string]any{}
		for k, child := range x {
			nested[k] = jsonTypeSchema(child)
		}
		return map[string]any{
			"type":       "object",
			"properties": nested,
		}
	default:
		return map[string]any{"type": "string"}
	}
}
