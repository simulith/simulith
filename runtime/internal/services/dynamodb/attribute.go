package dynamodb

import (
	"encoding/json"
	"fmt"
	"strings"
)

var attributeValueTypes = map[string]struct{}{
	"S": {}, "N": {}, "B": {},
	"SS": {}, "NS": {}, "BS": {},
	"M": {}, "L": {},
	"NULL": {}, "BOOL": {},
}

// attributeWireType returns the single type key in an AttributeValue object.
func attributeWireType(raw json.RawMessage) (string, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return "", fmt.Errorf("invalid AttributeValue")
	}
	if len(m) != 1 {
		return "", fmt.Errorf("AttributeValue must contain exactly one type")
	}
	for typ := range m {
		if _, ok := attributeValueTypes[typ]; !ok {
			return "", fmt.Errorf("unsupported AttributeValue type %q", typ)
		}
		return typ, nil
	}
	return "", fmt.Errorf("invalid AttributeValue")
}

func validateAttributeValue(raw json.RawMessage, isKeyAttr bool) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("invalid AttributeValue")
	}
	if len(m) != 1 {
		return fmt.Errorf("AttributeValue must contain exactly one type")
	}

	for typ, val := range m {
		switch typ {
		case "S":
			var s string
			if err := json.Unmarshal(val, &s); err != nil {
				return fmt.Errorf("invalid String AttributeValue")
			}
			if isKeyAttr && s == "" {
				return fmt.Errorf("key attribute value cannot be empty")
			}
		case "N":
			var n string
			if err := json.Unmarshal(val, &n); err != nil {
				return fmt.Errorf("invalid Number AttributeValue")
			}
			if isKeyAttr && n == "" {
				return fmt.Errorf("key attribute value cannot be empty")
			}
		case "B":
			var b string
			if err := json.Unmarshal(val, &b); err != nil {
				return fmt.Errorf("invalid Binary AttributeValue")
			}
			if isKeyAttr && b == "" {
				return fmt.Errorf("key attribute value cannot be empty")
			}
		case "SS", "NS", "BS":
			if isKeyAttr {
				return fmt.Errorf("key attribute cannot use set type")
			}
			var set []json.RawMessage
			if err := json.Unmarshal(val, &set); err != nil {
				return fmt.Errorf("invalid set AttributeValue")
			}
			if len(set) == 0 {
				return fmt.Errorf("set AttributeValue cannot be empty")
			}
		case "M":
			var nested map[string]json.RawMessage
			if err := json.Unmarshal(val, &nested); err != nil {
				return fmt.Errorf("invalid Map AttributeValue")
			}
			for _, child := range nested {
				if err := validateAttributeValue(child, false); err != nil {
					return err
				}
			}
		case "L":
			var list []json.RawMessage
			if err := json.Unmarshal(val, &list); err != nil {
				return fmt.Errorf("invalid List AttributeValue")
			}
			for _, child := range list {
				if err := validateAttributeValue(child, false); err != nil {
					return err
				}
			}
		case "NULL":
			var null bool
			if err := json.Unmarshal(val, &null); err != nil || !null {
				return fmt.Errorf("NULL AttributeValue must be true")
			}
		case "BOOL":
			var b bool
			if err := json.Unmarshal(val, &b); err != nil {
				return fmt.Errorf("invalid Boolean AttributeValue")
			}
		default:
			return fmt.Errorf("unsupported AttributeValue type %q", typ)
		}
	}
	return nil
}

func validateAttributeMap(attrs map[string]json.RawMessage, keyAttrs map[string]struct{}) error {
	for name, raw := range attrs {
		_, isKey := keyAttrs[name]
		if err := validateAttributeValue(raw, isKey); err != nil {
			return err
		}
	}
	return nil
}

func definitionTypeToWire(defType string) string {
	switch defType {
	case "S", "N", "B":
		return defType
	default:
		return ""
	}
}

func validateKeyTypes(attrs map[string]json.RawMessage, keyNames []string, definitions []AttributeDefinition) error {
	defTypes := map[string]string{}
	for _, def := range definitions {
		defTypes[def.AttributeName] = def.AttributeType
	}

	for _, name := range keyNames {
		raw, ok := attrs[name]
		if !ok {
			return fmt.Errorf("missing key attribute %q", name)
		}
		wireType, err := attributeWireType(raw)
		if err != nil {
			return err
		}
		expected := definitionTypeToWire(defTypes[name])
		if expected == "" {
			return fmt.Errorf("unknown key attribute %q", name)
		}
		if wireType != expected {
			return fmt.Errorf("key attribute %q type mismatch: expected %s, got %s", name, expected, wireType)
		}
	}
	return nil
}

func keyAttributeNames(schema []KeySchemaElement) ([]string, error) {
	if len(schema) == 0 {
		return nil, fmt.Errorf("table has no key schema")
	}
	names := make([]string, 0, len(schema))
	for _, el := range schema {
		name := strings.TrimSpace(el.AttributeName)
		if name == "" {
			return nil, fmt.Errorf("KeySchema AttributeName is required")
		}
		names = append(names, name)
	}
	return names, nil
}

func keyAttrSet(names []string) map[string]struct{} {
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		set[name] = struct{}{}
	}
	return set
}

func canonicalItemKey(attrs map[string]json.RawMessage, keyNames []string) (string, error) {
	subset := make(map[string]json.RawMessage, len(keyNames))
	for _, name := range keyNames {
		raw, ok := attrs[name]
		if !ok {
			return "", fmt.Errorf("missing key attribute %q", name)
		}
		subset[name] = raw
	}
	data, err := json.Marshal(subset)
	if err != nil {
		return "", fmt.Errorf("failed to encode item key")
	}
	return string(data), nil
}
