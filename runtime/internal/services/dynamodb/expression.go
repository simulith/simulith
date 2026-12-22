package dynamodb

import (
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

type expressionContext struct {
	names  map[string]string
	values map[string]json.RawMessage
}

func newExpressionContext(names map[string]string, values map[string]json.RawMessage) expressionContext {
	if names == nil {
		names = map[string]string{}
	}
	if values == nil {
		values = map[string]json.RawMessage{}
	}
	return expressionContext{names: names, values: values}
}

func (c expressionContext) resolveAttr(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", fmt.Errorf("attribute name is required")
	}
	if strings.HasPrefix(token, "#") {
		name, ok := c.names[token]
		if !ok {
			return "", fmt.Errorf("undefined ExpressionAttributeName %q", token)
		}
		return name, nil
	}
	return token, nil
}

func (c expressionContext) resolveValue(token string) (json.RawMessage, error) {
	token = strings.TrimSpace(token)
	if !strings.HasPrefix(token, ":") {
		return nil, fmt.Errorf("value placeholder must start with ':'")
	}
	val, ok := c.values[token]
	if !ok {
		return nil, fmt.Errorf("undefined ExpressionAttributeValue %q", token)
	}
	return val, nil
}

type keyConditionMatcher func(keys map[string]json.RawMessage) (bool, error)

func parseKeyConditionExpression(expr string, ctx expressionContext, hashAttr, rangeAttr string) (keyConditionMatcher, error) {
	expr = strings.TrimSpace(expr)
	expr = unwrapExpressionParens(expr)
	if expr == "" {
		return nil, fmt.Errorf("KeyConditionExpression is required")
	}
	hashPart, rangePart, err := splitKeyCondition(expr)
	if err != nil {
		return nil, err
	}

	hashClause, err := parseEqualityClause(hashPart, ctx)
	if err != nil {
		return nil, err
	}
	if hashClause.attr != hashAttr {
		return nil, fmt.Errorf("KeyConditionExpression must constrain hash key %q", hashAttr)
	}
	hashValue := hashClause.value

	var rangeMatcher func(keys map[string]json.RawMessage) (bool, error)
	if rangePart != "" {
		if rangeAttr == "" {
			return nil, fmt.Errorf("range key condition not allowed on hash-only table")
		}
		rangeMatcher, err = parseRangeKeyClause(rangePart, ctx, rangeAttr)
		if err != nil {
			return nil, err
		}
	}

	return func(keys map[string]json.RawMessage) (bool, error) {
		got, ok := keys[hashAttr]
		if !ok {
			return false, nil
		}
		eq, err := attributeValuesEqual(got, hashValue)
		if err != nil || !eq {
			return false, err
		}
		if rangeMatcher == nil {
			return true, nil
		}
		return rangeMatcher(keys)
	}, nil
}

type equalityClause struct {
	attr  string
	value json.RawMessage
}

func parseEqualityClause(clause string, ctx expressionContext) (equalityClause, error) {
	clause = strings.TrimSpace(clause)
	parts := strings.SplitN(clause, "=", 2)
	if len(parts) != 2 {
		return equalityClause{}, fmt.Errorf("invalid condition clause %q", clause)
	}
	attr, err := ctx.resolveAttr(parts[0])
	if err != nil {
		return equalityClause{}, err
	}
	val, err := ctx.resolveValue(parts[1])
	if err != nil {
		return equalityClause{}, err
	}
	return equalityClause{attr: attr, value: val}, nil
}

func parseRangeKeyClause(clause string, ctx expressionContext, rangeAttr string) (func(map[string]json.RawMessage) (bool, error), error) {
	clause = normalizeFunctionCallSpacing(strings.TrimSpace(clause))
	lower := strings.ToLower(clause)

	if strings.HasPrefix(lower, "begins_with(") {
		m, err := parseBeginsWithFilterClause(clause, ctx, rangeAttr)
		if err != nil {
			return nil, err
		}
		return func(keys map[string]json.RawMessage) (bool, error) {
			return m(keys)
		}, nil
	}

	if strings.Contains(lower, " between ") {
		parts := strings.SplitN(clause, " BETWEEN ", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid BETWEEN clause")
		}
		attr, err := ctx.resolveAttr(strings.TrimSpace(parts[0]))
		if err != nil {
			return nil, err
		}
		if attr != rangeAttr {
			return nil, fmt.Errorf("range key condition must use %q", rangeAttr)
		}
		bounds := strings.SplitN(parts[1], " AND ", 2)
		if len(bounds) != 2 {
			return nil, fmt.Errorf("invalid BETWEEN clause")
		}
		low, err := ctx.resolveValue(bounds[0])
		if err != nil {
			return nil, err
		}
		high, err := ctx.resolveValue(bounds[1])
		if err != nil {
			return nil, err
		}
		return func(keys map[string]json.RawMessage) (bool, error) {
			got, ok := keys[rangeAttr]
			if !ok {
				return false, nil
			}
			cmpLow, err := compareAttributeValues(got, low)
			if err != nil {
				return false, err
			}
			cmpHigh, err := compareAttributeValues(got, high)
			if err != nil {
				return false, err
			}
			return cmpLow >= 0 && cmpHigh <= 0, nil
		}, nil
	}

	for _, op := range []string{"<=", ">=", "<>", "!=", "<", ">", "="} {
		if idx := strings.Index(clause, op); idx > 0 {
			attrToken := strings.TrimSpace(clause[:idx])
			valToken := strings.TrimSpace(clause[idx+len(op):])
			attr, err := ctx.resolveAttr(attrToken)
			if err != nil {
				return nil, err
			}
			if attr != rangeAttr {
				return nil, fmt.Errorf("range key condition must use %q", rangeAttr)
			}
			val, err := ctx.resolveValue(valToken)
			if err != nil {
				return nil, err
			}
			op := op
			return func(keys map[string]json.RawMessage) (bool, error) {
				got, ok := keys[rangeAttr]
				if !ok {
					return false, nil
				}
				cmp, err := compareAttributeValues(got, val)
				if err != nil {
					return false, err
				}
				switch op {
				case "=":
					return cmp == 0, nil
				case "<":
					return cmp < 0, nil
				case "<=":
					return cmp <= 0, nil
				case ">":
					return cmp > 0, nil
				case ">=":
					return cmp >= 0, nil
				case "<>", "!=":
					return cmp != 0, nil
				default:
					return false, fmt.Errorf("unsupported operator %q", op)
				}
			}, nil
		}
	}

	return nil, fmt.Errorf("unsupported range key condition")
}

type filterMatcher func(attrs map[string]json.RawMessage) (bool, error)

func parseFilterExpression(expr string, ctx expressionContext) (filterMatcher, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return func(map[string]json.RawMessage) (bool, error) { return true, nil }, nil
	}
	clauses := splitAND(expr)
	matchers := make([]filterMatcher, 0, len(clauses))
	for _, clause := range clauses {
		m, err := parseFilterClause(clause, ctx)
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

func parseFilterClause(clause string, ctx expressionContext) (filterMatcher, error) {
	clause = normalizeFunctionCallSpacing(strings.TrimSpace(clause))
	lower := strings.ToLower(clause)

	if strings.HasPrefix(lower, "attribute_exists(") || strings.HasPrefix(lower, "attribute_not_exists(") {
		cm, err := parseConditionClause(clause, ctx)
		if err != nil {
			return nil, err
		}
		return func(attrs map[string]json.RawMessage) (bool, error) {
			return cm(attrs)
		}, nil
	}

	if strings.HasPrefix(lower, "contains(") {
		return parseContainsFilterClause(clause, ctx)
	}

	if strings.HasPrefix(lower, "begins_with(") {
		return parseBeginsWithFilterClause(clause, ctx, "")
	}

	clause = strings.TrimSpace(clause)
	for _, op := range []string{"<=", ">=", "<>", "!=", "<", ">", "="} {
		if idx := strings.Index(clause, op); idx > 0 {
			attr, err := ctx.resolveAttr(strings.TrimSpace(clause[:idx]))
			if err != nil {
				return nil, err
			}
			val, err := ctx.resolveValue(strings.TrimSpace(clause[idx+len(op):]))
			if err != nil {
				return nil, err
			}
			op := op
			return func(attrs map[string]json.RawMessage) (bool, error) {
				got, ok := attrs[attr]
				if !ok {
					return false, nil
				}
				cmp, err := compareAttributeValues(got, val)
				if err != nil {
					return false, err
				}
				switch op {
				case "=":
					return cmp == 0, nil
				case "<":
					return cmp < 0, nil
				case "<=":
					return cmp <= 0, nil
				case ">":
					return cmp > 0, nil
				case ">=":
					return cmp >= 0, nil
				case "<>", "!=":
					return cmp != 0, nil
				default:
					return false, fmt.Errorf("unsupported operator %q", op)
				}
			}, nil
		}
	}
	return nil, fmt.Errorf("unsupported FilterExpression clause %q", clause)
}

func parseTwoArgFunction(clause, fnName string) (string, string, error) {
	start := strings.Index(strings.ToLower(clause), fnName+"(")
	if start < 0 {
		return "", "", fmt.Errorf("invalid %s clause", fnName)
	}
	start += len(fnName) + 1
	end := strings.LastIndex(clause, ")")
	if end <= start {
		return "", "", fmt.Errorf("invalid %s clause", fnName)
	}
	inner := clause[start:end]
	parts := strings.SplitN(inner, ",", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid %s clause", fnName)
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), nil
}

func parseContainsFilterClause(clause string, ctx expressionContext) (filterMatcher, error) {
	attrRef, valRef, err := parseTwoArgFunction(clause, "contains")
	if err != nil {
		return nil, err
	}
	attr, err := ctx.resolveAttr(attrRef)
	if err != nil {
		return nil, err
	}
	needle, err := ctx.resolveValue(valRef)
	if err != nil {
		return nil, err
	}
	needleStr, err := stringAttributeValue(needle)
	if err != nil {
		return nil, err
	}
	return func(attrs map[string]json.RawMessage) (bool, error) {
		got, ok := attrs[attr]
		if !ok {
			return false, nil
		}
		gotStr, err := stringAttributeValue(got)
		if err != nil {
			return false, err
		}
		return strings.Contains(gotStr, needleStr), nil
	}, nil
}

// parseBeginsWithFilterClause matches begins_with on any attribute (filter). Pass rangeAttr non-empty to
// enforce range-key KeyCondition usage.
func parseBeginsWithFilterClause(clause string, ctx expressionContext, rangeAttr string) (filterMatcher, error) {
	attrRef, valRef, err := parseTwoArgFunction(clause, "begins_with")
	if err != nil {
		return nil, err
	}
	attr, err := ctx.resolveAttr(attrRef)
	if err != nil {
		return nil, err
	}
	if rangeAttr != "" && attr != rangeAttr {
		return nil, fmt.Errorf("range key condition must use %q", rangeAttr)
	}
	prefix, err := ctx.resolveValue(valRef)
	if err != nil {
		return nil, err
	}
	prefixStr, err := stringAttributeValue(prefix)
	if err != nil {
		return nil, err
	}
	targetAttr := attr
	return func(attrs map[string]json.RawMessage) (bool, error) {
		got, ok := attrs[targetAttr]
		if !ok {
			return false, nil
		}
		gotStr, err := stringAttributeValue(got)
		if err != nil {
			return false, err
		}
		return strings.HasPrefix(gotStr, prefixStr), nil
	}, nil
}

func splitAND(expr string) []string {
	parts := strings.Split(expr, " AND ")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// unwrapExpressionParens strips a single outer (...) wrapper (PynamoDB wraps AND clauses).
func unwrapExpressionParens(expr string) string {
	expr = strings.TrimSpace(expr)
	for {
		if len(expr) < 2 || expr[0] != '(' || expr[len(expr)-1] != ')' {
			return expr
		}
		inner := strings.TrimSpace(expr[1 : len(expr)-1])
		if parenDepth(inner) != 0 {
			return expr
		}
		expr = inner
	}
}

func parenDepth(s string) int {
	depth := 0
	for _, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return -1
			}
		}
	}
	return depth
}

func normalizeFunctionCallSpacing(clause string) string {
	clause = strings.ReplaceAll(clause, "( ", "(")
	clause = strings.ReplaceAll(clause, " (", "(")
	return clause
}

func splitKeyCondition(expr string) (hashPart, rangePart string, err error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return "", "", fmt.Errorf("invalid KeyConditionExpression")
	}
	andIdx := strings.Index(expr, " AND ")
	if andIdx < 0 {
		return expr, "", nil
	}
	hashPart = strings.TrimSpace(expr[:andIdx])
	rangePart = strings.TrimSpace(expr[andIdx+5:])
	if hashPart == "" || rangePart == "" {
		return "", "", fmt.Errorf("invalid KeyConditionExpression")
	}
	return hashPart, rangePart, nil
}

func attributeValuesEqual(a, b json.RawMessage) (bool, error) {
	cmp, err := compareAttributeValues(a, b)
	return cmp == 0, err
}

func compareAttributeValues(a, b json.RawMessage) (int, error) {
	typeA, err := attributeWireType(a)
	if err != nil {
		return 0, err
	}
	typeB, err := attributeWireType(b)
	if err != nil {
		return 0, err
	}
	if typeA != typeB {
		return 0, fmt.Errorf("AttributeValue type mismatch")
	}
	switch typeA {
	case "S", "B":
		av, err := stringAttributeValue(a)
		if err != nil {
			return 0, err
		}
		bv, err := stringAttributeValue(b)
		if err != nil {
			return 0, err
		}
		return strings.Compare(av, bv), nil
	case "N":
		an, err := numberAttributeValue(a)
		if err != nil {
			return 0, err
		}
		bn, err := numberAttributeValue(b)
		if err != nil {
			return 0, err
		}
		return an.Cmp(bn), nil
	default:
		return 0, fmt.Errorf("comparison not supported for type %q", typeA)
	}
}

func stringAttributeValue(raw json.RawMessage) (string, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return "", fmt.Errorf("invalid AttributeValue")
	}
	val, ok := m["S"]
	if !ok {
		val, ok = m["B"]
		if !ok {
			return "", fmt.Errorf("expected String or Binary AttributeValue")
		}
	}
	var s string
	if err := json.Unmarshal(val, &s); err != nil {
		return "", fmt.Errorf("invalid String AttributeValue")
	}
	return s, nil
}

func numberAttributeValue(raw json.RawMessage) (*big.Rat, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("invalid AttributeValue")
	}
	val, ok := m["N"]
	if !ok {
		return nil, fmt.Errorf("expected Number AttributeValue")
	}
	var s string
	if err := json.Unmarshal(val, &s); err != nil {
		return nil, fmt.Errorf("invalid Number AttributeValue")
	}
	r := new(big.Rat)
	if _, ok := r.SetString(s); !ok {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			r.SetFloat64(f)
			return r, nil
		}
		return nil, fmt.Errorf("invalid number %q", s)
	}
	return r, nil
}

func parseExclusiveStartKey(raw map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make(map[string]json.RawMessage, len(raw))
	for name, val := range raw {
		out[name] = val
	}
	return out, nil
}

type pageRequest struct {
	limit             int
	exclusiveStartKey map[string]json.RawMessage
}

type pageResult struct {
	items            []loadedItem
	count            int
	scannedCount     int
	pageBytes        int
	lastEvaluatedKey map[string]any
}

func paginateItems(
	items []loadedItem,
	req pageRequest,
	hashAttr, rangeAttr string,
	passesFilter func(loadedItem) (bool, error),
) (pageResult, error) {
	return paginateItemsWithResume(items, req, hashAttr, rangeAttr, false, passesFilter)
}

func paginateItemsWithResume(
	items []loadedItem,
	req pageRequest,
	hashAttr, rangeAttr string,
	exactResume bool,
	passesFilter func(loadedItem) (bool, error),
) (pageResult, error) {
	var out pageResult
	startIdx := 0
	if len(req.exclusiveStartKey) > 0 {
		found := false
		for i, it := range items {
			if exactResume {
				if primaryKeysEqual(it.keys, req.exclusiveStartKey, hashAttr, rangeAttr) {
					startIdx = i + 1
					found = true
					break
				}
				continue
			}
			cmp, err := comparePrimaryKeys(it.keys, req.exclusiveStartKey, hashAttr, rangeAttr)
			if err != nil {
				return pageResult{}, err
			}
			if cmp > 0 {
				startIdx = i
				found = true
				break
			}
		}
		if !found {
			return pageResult{}, nil
		}
	}

	limit := req.limit
	if limit <= 0 {
		limit = len(items) - startIdx
	}

	for i := startIdx; i < len(items); i++ {
		if out.scannedCount >= limit {
			out.lastEvaluatedKey = items[i-1].keyMap()
			break
		}
		out.scannedCount++
		ok, err := passesFilter(items[i])
		if err != nil {
			return pageResult{}, err
		}
		if ok {
			itemSize := itemResponseByteSize(items[i].attrs)
			if out.count > 0 && out.pageBytes+itemSize > maxQueryScanPageBytes {
				out.lastEvaluatedKey = out.items[len(out.items)-1].keyMap()
				break
			}
			out.items = append(out.items, items[i])
			out.count++
			out.pageBytes += itemSize
		}
		if out.scannedCount >= limit && i+1 < len(items) {
			out.lastEvaluatedKey = items[i].keyMap()
			break
		}
		if out.lastEvaluatedKey != nil {
			break
		}
	}

	return out, nil
}

func primaryKeysEqual(a, b map[string]json.RawMessage, hashAttr, rangeAttr string) bool {
	cmp, err := comparePrimaryKeys(a, b, hashAttr, rangeAttr)
	return err == nil && cmp == 0
}

func sortItemsByRangeKey(items []loadedItem, rangeAttr string, forward bool) error {
	return sortItemsByAttrKey(items, func(it loadedItem) map[string]json.RawMessage { return it.keys }, rangeAttr, forward)
}

func sortItemsByAttrKey(items []loadedItem, attrs func(loadedItem) map[string]json.RawMessage, rangeAttr string, forward bool) error {
	if rangeAttr == "" {
		return nil
	}
	less := func(i, j int) bool {
		src := attrs(items[i])
		dst := attrs(items[j])
		cmp, err := compareAttributeValues(src[rangeAttr], dst[rangeAttr])
		if err != nil {
			return items[i].canonicalKey < items[j].canonicalKey
		}
		if forward {
			return cmp < 0
		}
		return cmp > 0
	}
	// simple insertion sort for small local tables
	for i := 1; i < len(items); i++ {
		for j := i; j > 0; j-- {
			if !less(j, j-1) {
				break
			}
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
	return nil
}

func sortItemsByCanonicalKey(items []loadedItem) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0; j-- {
			if items[j].canonicalKey >= items[j-1].canonicalKey {
				break
			}
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}
