package cognito

import "strings"

var cognitoStandardAttributes = map[string]struct{}{
	"address": {}, "birthdate": {}, "email": {}, "family_name": {}, "gender": {},
	"given_name": {}, "locale": {}, "middle_name": {}, "name": {}, "nickname": {},
	"phone_number": {}, "picture": {}, "preferred_username": {}, "profile": {},
	"updated_at": {}, "website": {}, "zoneinfo": {},
}

func schemaBaseName(name string) string {
	name = strings.TrimSpace(name)
	return strings.TrimPrefix(name, "custom:")
}

func schemaAttributeName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return name
	}
	if strings.HasPrefix(name, "custom:") {
		return name
	}
	if _, ok := cognitoStandardAttributes[name]; ok {
		return name
	}
	return "custom:" + name
}

func extractSchemaItems(cfg map[string]any) []map[string]any {
	raw, ok := cfg["Schema"]
	if !ok {
		return nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		out = append(out, cloneMap(m))
	}
	return out
}

func schemaToSchemaAttributes(items []map[string]any) []map[string]any {
	if len(items) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		attr := cloneMap(item)
		if n, ok := attr["Name"].(string); ok {
			attr["Name"] = schemaAttributeName(n)
		}
		out = append(out, attr)
	}
	return out
}

func applySchemaAttributesToView(view map[string]any, cfg map[string]any) {
	items := extractSchemaItems(cfg)
	if len(items) == 0 {
		return
	}
	view["SchemaAttributes"] = schemaToSchemaAttributes(items)
	delete(view, "Schema")
}

func mergeCustomAttributesIntoConfig(cfg map[string]any, custom []map[string]any) {
	if len(custom) == 0 {
		return
	}
	existing := extractSchemaItems(cfg)
	byName := make(map[string]int, len(existing))
	for i, item := range existing {
		if n, ok := item["Name"].(string); ok {
			byName[schemaBaseName(n)] = i
		}
	}
	for _, c := range custom {
		name, _ := c["Name"].(string)
		base := schemaBaseName(name)
		if base == "" {
			continue
		}
		entry := cloneMap(c)
		entry["Name"] = base
		if idx, ok := byName[base]; ok {
			existing[idx] = entry
		} else {
			existing = append(existing, entry)
			byName[base] = len(existing) - 1
		}
	}
	cfg["Schema"] = schemaItemsToAny(existing)
}

func schemaItemsToAny(items []map[string]any) []any {
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = item
	}
	return out
}
