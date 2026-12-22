package dynamodb

import (
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

type setAssignment struct {
	attr  string
	value json.RawMessage
}

type pathValueAssignment struct {
	attr  string
	value json.RawMessage
}

type deleteAssignment struct {
	attr     string
	value    json.RawMessage
	hasValue bool
}

var updateActionKeywords = []string{"SET", "REMOVE", "ADD", "DELETE"}

func applyUpdateExpression(
	expr string,
	ctx expressionContext,
	keyAttrs map[string]struct{},
	attrs map[string]json.RawMessage,
) error {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return fmt.Errorf("UpdateExpression is required")
	}

	remaining := expr
	for strings.TrimSpace(remaining) != "" {
		trimmed := strings.TrimSpace(remaining)
		upperRemaining := strings.ToUpper(trimmed)

		switch {
		case strings.HasPrefix(upperRemaining, "SET "):
			chunk, rest, err := takeUpdateActionChunk(trimmed[4:])
			if err != nil {
				return err
			}
			assignments, err := parseSetAssignments(chunk, ctx)
			if err != nil {
				return err
			}
			for _, a := range assignments {
				if _, isKey := keyAttrs[a.attr]; isKey {
					return fmt.Errorf("cannot update key attribute %q", a.attr)
				}
				val := append(json.RawMessage(nil), a.value...)
				attrs[a.attr] = val
			}
			remaining = rest
		case strings.HasPrefix(upperRemaining, "REMOVE "):
			chunk, rest, err := takeUpdateActionChunk(trimmed[7:])
			if err != nil {
				return err
			}
			paths, err := parseRemovePaths(chunk, ctx)
			if err != nil {
				return err
			}
			for _, name := range paths {
				if _, isKey := keyAttrs[name]; isKey {
					return fmt.Errorf("cannot remove key attribute %q", name)
				}
				delete(attrs, name)
			}
			remaining = rest
		case strings.HasPrefix(upperRemaining, "ADD "):
			chunk, rest, err := takeUpdateActionChunk(trimmed[4:])
			if err != nil {
				return err
			}
			assignments, err := parsePathValueAssignments(chunk, ctx, "ADD")
			if err != nil {
				return err
			}
			for _, a := range assignments {
				if _, isKey := keyAttrs[a.attr]; isKey {
					return fmt.Errorf("cannot update key attribute %q", a.attr)
				}
				if err := applyAddAssignment(attrs, a.attr, a.value); err != nil {
					return err
				}
			}
			remaining = rest
		case strings.HasPrefix(upperRemaining, "DELETE "):
			chunk, rest, err := takeUpdateActionChunk(trimmed[7:])
			if err != nil {
				return err
			}
			assignments, err := parseDeleteAssignments(chunk, ctx)
			if err != nil {
				return err
			}
			for _, a := range assignments {
				if _, isKey := keyAttrs[a.attr]; isKey {
					return fmt.Errorf("cannot update key attribute %q", a.attr)
				}
				if err := applyDeleteAssignment(attrs, a); err != nil {
					return err
				}
			}
			remaining = rest
		default:
			return fmt.Errorf("unsupported UpdateExpression")
		}
	}
	return nil
}

func takeUpdateActionChunk(body string) (chunk, rest string, err error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return "", "", fmt.Errorf("invalid UpdateExpression")
	}
	idx := len(body)
	upper := strings.ToUpper(body)
	for _, keyword := range updateActionKeywords {
		needle := " " + keyword + " "
		if i := strings.Index(upper, needle); i >= 0 && i < idx {
			idx = i
		}
	}
	if idx == len(body) {
		return body, "", nil
	}
	return strings.TrimSpace(body[:idx]), strings.TrimSpace(body[idx:]), nil
}

func parseSetAssignments(chunk string, ctx expressionContext) ([]setAssignment, error) {
	parts := strings.Split(chunk, ",")
	out := make([]setAssignment, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		eq := strings.Index(part, "=")
		if eq <= 0 {
			return nil, fmt.Errorf("invalid SET assignment %q", part)
		}
		attr, err := ctx.resolveAttr(strings.TrimSpace(part[:eq]))
		if err != nil {
			return nil, err
		}
		val, err := ctx.resolveValue(strings.TrimSpace(part[eq+1:]))
		if err != nil {
			return nil, err
		}
		out = append(out, setAssignment{attr: attr, value: val})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("SET clause requires at least one assignment")
	}
	return out, nil
}

func parsePathValueAssignments(chunk string, ctx expressionContext, action string) ([]pathValueAssignment, error) {
	parts := strings.Split(chunk, ",")
	out := make([]pathValueAssignment, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		attr, val, err := splitPathOperand(part, ctx)
		if err != nil {
			return nil, fmt.Errorf("invalid %s assignment %q: %w", action, part, err)
		}
		out = append(out, pathValueAssignment{attr: attr, value: val})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s clause requires at least one assignment", action)
	}
	return out, nil
}

func parseDeleteAssignments(chunk string, ctx expressionContext) ([]deleteAssignment, error) {
	parts := strings.Split(chunk, ",")
	out := make([]deleteAssignment, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		fields := strings.Fields(part)
		switch len(fields) {
		case 1:
			attr, err := ctx.resolveAttr(fields[0])
			if err != nil {
				return nil, err
			}
			out = append(out, deleteAssignment{attr: attr})
		case 2:
			attr, err := ctx.resolveAttr(fields[0])
			if err != nil {
				return nil, err
			}
			val, err := ctx.resolveValue(fields[1])
			if err != nil {
				return nil, err
			}
			out = append(out, deleteAssignment{attr: attr, value: val, hasValue: true})
		default:
			return nil, fmt.Errorf("invalid DELETE assignment %q", part)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("DELETE clause requires at least one assignment")
	}
	return out, nil
}

func splitPathOperand(part string, ctx expressionContext) (string, json.RawMessage, error) {
	fields := strings.Fields(part)
	if len(fields) != 2 {
		return "", nil, fmt.Errorf("expected path and value placeholder")
	}
	attr, err := ctx.resolveAttr(fields[0])
	if err != nil {
		return "", nil, err
	}
	val, err := ctx.resolveValue(fields[1])
	if err != nil {
		return "", nil, err
	}
	return attr, val, nil
}

func parseRemovePaths(chunk string, ctx expressionContext) ([]string, error) {
	parts := strings.Split(chunk, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, err := ctx.resolveAttr(part)
		if err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("REMOVE clause requires at least one path")
	}
	return out, nil
}

func applyAddAssignment(attrs map[string]json.RawMessage, attr string, delta json.RawMessage) error {
	existing, ok := attrs[attr]
	if !ok {
		deltaType, err := attributeWireType(delta)
		if err != nil {
			return err
		}
		switch deltaType {
		case "N", "SS", "NS", "BS":
			attrs[attr] = append(json.RawMessage(nil), delta...)
			return nil
		default:
			return fmt.Errorf("ADD action is only supported for Number and Set types")
		}
	}

	existingType, err := attributeWireType(existing)
	if err != nil {
		return err
	}
	deltaType, err := attributeWireType(delta)
	if err != nil {
		return err
	}

	switch existingType {
	case "N":
		if deltaType != "N" {
			return fmt.Errorf("ADD action is only supported for Number and Set types")
		}
		updated, err := addNumberAttributes(existing, delta)
		if err != nil {
			return err
		}
		attrs[attr] = updated
		return nil
	case "SS", "NS", "BS":
		if deltaType != existingType {
			return fmt.Errorf("ADD action is only supported for Number and Set types")
		}
		updated, err := mergeSetAttributes(existing, delta)
		if err != nil {
			return err
		}
		attrs[attr] = updated
		return nil
	default:
		return fmt.Errorf("ADD action is only supported for Number and Set types")
	}
}

func applyDeleteAssignment(attrs map[string]json.RawMessage, op deleteAssignment) error {
	if !op.hasValue {
		delete(attrs, op.attr)
		return nil
	}

	existing, ok := attrs[op.attr]
	if !ok {
		return nil
	}
	existingType, err := attributeWireType(existing)
	if err != nil {
		return err
	}
	if existingType != "SS" && existingType != "NS" && existingType != "BS" {
		return fmt.Errorf("DELETE with operand is only supported for Set types")
	}
	deltaType, err := attributeWireType(op.value)
	if err != nil {
		return err
	}
	if deltaType != existingType {
		return fmt.Errorf("DELETE with operand is only supported for Set types")
	}
	updated, err := subtractSetAttributes(existing, op.value)
	if err != nil {
		return err
	}
	if updated == nil {
		delete(attrs, op.attr)
		return nil
	}
	attrs[op.attr] = updated
	return nil
}

func addNumberAttributes(existing, delta json.RawMessage) (json.RawMessage, error) {
	base, err := numberAttributeValue(existing)
	if err != nil {
		return nil, err
	}
	d, err := numberAttributeValue(delta)
	if err != nil {
		return nil, err
	}
	sum := new(big.Rat).Add(base, d)
	return marshalNumberAttribute(sum), nil
}

func marshalNumberAttribute(n *big.Rat) json.RawMessage {
	s := n.FloatString(6)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-0" {
		s = "0"
	}
	raw, _ := json.Marshal(map[string]string{"N": s})
	return raw
}

func mergeSetAttributes(existing, delta json.RawMessage) (json.RawMessage, error) {
	existingType, err := attributeWireType(existing)
	if err != nil {
		return nil, err
	}
	existingVals, err := setAttributeValues(existing, existingType)
	if err != nil {
		return nil, err
	}
	deltaVals, err := setAttributeValues(delta, existingType)
	if err != nil {
		return nil, err
	}
	merged := append([]string(nil), existingVals...)
	for _, v := range deltaVals {
		if !stringSliceContains(merged, v) {
			merged = append(merged, v)
		}
	}
	sort.Strings(merged)
	return marshalSetAttribute(existingType, merged), nil
}

func subtractSetAttributes(existing, delta json.RawMessage) (json.RawMessage, error) {
	existingType, err := attributeWireType(existing)
	if err != nil {
		return nil, err
	}
	existingVals, err := setAttributeValues(existing, existingType)
	if err != nil {
		return nil, err
	}
	deltaVals, err := setAttributeValues(delta, existingType)
	if err != nil {
		return nil, err
	}
	remaining := make([]string, 0, len(existingVals))
	for _, v := range existingVals {
		if !stringSliceContains(deltaVals, v) {
			remaining = append(remaining, v)
		}
	}
	if len(remaining) == 0 {
		return nil, nil
	}
	sort.Strings(remaining)
	return marshalSetAttribute(existingType, remaining), nil
}

func setAttributeValues(raw json.RawMessage, setType string) ([]string, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("invalid AttributeValue")
	}
	val, ok := m[setType]
	if !ok {
		return nil, fmt.Errorf("expected %s AttributeValue", setType)
	}
	var items []string
	if err := json.Unmarshal(val, &items); err != nil {
		return nil, fmt.Errorf("invalid set AttributeValue")
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("set must not be empty")
	}
	return items, nil
}

func marshalSetAttribute(setType string, items []string) json.RawMessage {
	payload := map[string][]string{setType: items}
	raw, _ := json.Marshal(payload)
	return raw
}

func stringSliceContains(items []string, target string) bool {
	for _, v := range items {
		if v == target {
			return true
		}
	}
	return false
}
