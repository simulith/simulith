package dynamodb

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/simulith/simulith/runtime/internal/state"
)

type loadedItem struct {
	canonicalKey string
	keys         map[string]json.RawMessage
	attrs        map[string]json.RawMessage
}

func (h *Handler) loadTableItems(tableName string) ([]loadedItem, error) {
	stored, err := h.Store.ListItemsForTable(context.Background(), tableName)
	if err != nil {
		return nil, err
	}
	items := make([]loadedItem, 0, len(stored))
	for _, row := range stored {
		item, err := decodeStoredItem(row)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func decodeStoredItem(row state.StoredItem) (loadedItem, error) {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(row.Key), &keys); err != nil {
		return loadedItem{}, fmt.Errorf("corrupt item key")
	}
	var attrs map[string]json.RawMessage
	if err := json.Unmarshal(row.JSON, &attrs); err != nil {
		return loadedItem{}, fmt.Errorf("corrupt item data")
	}
	return loadedItem{
		canonicalKey: row.Key,
		keys:         keys,
		attrs:        attrs,
	}, nil
}

func (it loadedItem) itemMap() map[string]any {
	return rawMessageMapToAny(it.attrs)
}

func (it loadedItem) projectedItemMap(projectNames []string) map[string]any {
	attrs := it.attrs
	if len(projectNames) > 0 {
		attrs = projectAttributes(it.attrs, projectNames)
	}
	return rawMessageMapToAny(attrs)
}

func (it loadedItem) keyMap() map[string]any {
	return rawMessageMapToAny(it.keys)
}

func rawMessageMapToAny(src map[string]json.RawMessage) map[string]any {
	out := make(map[string]any, len(src))
	for name, raw := range src {
		var v any
		if err := json.Unmarshal(raw, &v); err == nil {
			out[name] = v
		}
	}
	return out
}

func partitionAndSortAttrs(schema []KeySchemaElement) (hashAttr, rangeAttr string, err error) {
	if len(schema) == 0 {
		return "", "", fmt.Errorf("table has no key schema")
	}
	for _, el := range schema {
		switch el.KeyType {
		case "HASH":
			if hashAttr != "" {
				return "", "", fmt.Errorf("multiple HASH keys in schema")
			}
			hashAttr = el.AttributeName
		case "RANGE":
			if rangeAttr != "" {
				return "", "", fmt.Errorf("multiple RANGE keys in schema")
			}
			rangeAttr = el.AttributeName
		default:
			return "", "", fmt.Errorf("unsupported KeyType %q", el.KeyType)
		}
	}
	if hashAttr == "" {
		return "", "", fmt.Errorf("HASH key is required")
	}
	return hashAttr, rangeAttr, nil
}

func comparePrimaryKeys(a, b map[string]json.RawMessage, hashAttr, rangeAttr string) (int, error) {
	hashA, ok := a[hashAttr]
	if !ok {
		return 0, fmt.Errorf("missing hash key %q", hashAttr)
	}
	hashB, ok := b[hashAttr]
	if !ok {
		return 0, fmt.Errorf("missing hash key %q", hashAttr)
	}
	cmp, err := compareAttributeValues(hashA, hashB)
	if err != nil {
		return 0, err
	}
	if cmp != 0 || rangeAttr == "" {
		return cmp, nil
	}
	rangeA, ok := a[rangeAttr]
	if !ok {
		return 0, fmt.Errorf("missing range key %q", rangeAttr)
	}
	rangeB, ok := b[rangeAttr]
	if !ok {
		return 0, fmt.Errorf("missing range key %q", rangeAttr)
	}
	return compareAttributeValues(rangeA, rangeB)
}
