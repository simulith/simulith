package dynamodb

import (
	"encoding/json"
	"fmt"
	"strings"
)

type conditionMatcher func(attrs map[string]json.RawMessage) (bool, error)

func parseConditionExpression(expr string, ctx expressionContext) (conditionMatcher, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return func(map[string]json.RawMessage) (bool, error) { return true, nil }, nil
	}
	clauses := splitAND(expr)
	matchers := make([]conditionMatcher, 0, len(clauses))
	for _, clause := range clauses {
		m, err := parseConditionClause(clause, ctx)
		if err != nil {
			return nil, err
		}
		matchers = append(matchers, m)
	}
	return func(attrs map[string]json.RawMessage) (bool, error) {
		for _, m := range matchers {
			ok, err := m(attrs)
			if err != nil || !ok {
				return false, err
			}
		}
		return true, nil
	}, nil
}

func parseConditionClause(clause string, ctx expressionContext) (conditionMatcher, error) {
	clause = normalizeFunctionCallSpacing(strings.TrimSpace(clause))
	lower := strings.ToLower(clause)

	if strings.HasPrefix(lower, "attribute_exists(") {
		attr, err := parseSingleArgFunction(clause, "attribute_exists")
		if err != nil {
			return nil, err
		}
		name, err := ctx.resolveAttr(attr)
		if err != nil {
			return nil, err
		}
		return func(attrs map[string]json.RawMessage) (bool, error) {
			_, ok := attrs[name]
			return ok, nil
		}, nil
	}

	if strings.HasPrefix(lower, "attribute_not_exists(") {
		attr, err := parseSingleArgFunction(clause, "attribute_not_exists")
		if err != nil {
			return nil, err
		}
		name, err := ctx.resolveAttr(attr)
		if err != nil {
			return nil, err
		}
		return func(attrs map[string]json.RawMessage) (bool, error) {
			_, ok := attrs[name]
			return !ok, nil
		}, nil
	}

	filter, err := parseFilterClause(clause, ctx)
	if err != nil {
		return nil, err
	}
	return func(attrs map[string]json.RawMessage) (bool, error) {
		return filter(attrs)
	}, nil
}

func parseSingleArgFunction(clause, fnName string) (string, error) {
	start := strings.Index(strings.ToLower(clause), fnName+"(")
	if start < 0 {
		return "", fmt.Errorf("invalid %s clause", fnName)
	}
	start += len(fnName) + 1
	end := strings.LastIndex(clause, ")")
	if end <= start {
		return "", fmt.Errorf("invalid %s clause", fnName)
	}
	arg := strings.TrimSpace(clause[start:end])
	if arg == "" {
		return "", fmt.Errorf("invalid %s clause", fnName)
	}
	return arg, nil
}
