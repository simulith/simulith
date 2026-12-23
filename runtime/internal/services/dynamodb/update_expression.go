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

const ifNotExistsFn = "if_not_exists"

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

	evalBase := cloneAttrMap(attrs)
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
			assignments, err := parseSetAssignments(chunk, ctx, evalBase)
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

func parseSetAssignments(chunk string, ctx expressionContext, attrs map[string]json.RawMessage) ([]setAssignment, error) {
	parts := splitTopLevelCommas(chunk)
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
		lhsToken := strings.TrimSpace(part[:eq])
		if err := validateDocumentPathToken(lhsToken, ctx); err != nil {
			return nil, err
		}
		attr, err := ctx.resolveAttr(lhsToken)
		if err != nil {
			return nil, err
		}
		val, err := evaluateSetExpression(strings.TrimSpace(part[eq+1:]), ctx, attrs)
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

func splitTopLevelCommas(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	parts = append(parts, strings.TrimSpace(s[start:]))
	return parts
}

func evaluateSetExpression(expr string, ctx expressionContext, attrs map[string]json.RawMessage) (json.RawMessage, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, fmt.Errorf("invalid SET assignment")
	}
	if err := validateSetExpression(expr, ctx); err != nil {
		return nil, err
	}
	value, rest, err := parseSetAdditive(expr, ctx, attrs)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(rest) != "" {
		return nil, fmt.Errorf("invalid SET assignment %q", expr)
	}
	return value, nil
}

func parseSetAdditive(expr string, ctx expressionContext, attrs map[string]json.RawMessage) (json.RawMessage, string, error) {
	left, rest, err := parseSetFactor(expr, ctx, attrs)
	if err != nil {
		return nil, "", err
	}
	for {
		rest = strings.TrimSpace(rest)
		if rest == "" {
			return left, "", nil
		}
		var op rune
		switch {
		case strings.HasPrefix(rest, "+"):
			op = '+'
			rest = strings.TrimSpace(rest[1:])
		case strings.HasPrefix(rest, "-"):
			op = '-'
			rest = strings.TrimSpace(rest[1:])
		default:
			return left, rest, nil
		}
		right, after, err := parseSetFactor(rest, ctx, attrs)
		if err != nil {
			return nil, "", err
		}
		left, err = combineSetNumbers(left, right, op)
		if err != nil {
			return nil, "", err
		}
		rest = after
	}
}

func parseSetFactor(expr string, ctx expressionContext, attrs map[string]json.RawMessage) (json.RawMessage, string, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, "", fmt.Errorf("invalid SET assignment")
	}
	if err := rejectAlternateIfNotExistsCasing(expr); err != nil {
		return nil, "", err
	}
	if strings.HasPrefix(expr, ifNotExistsFn) {
		inner, rest, err := parseIfNotExistsCall(expr)
		if err != nil {
			return nil, "", err
		}
		val, err := evalIfNotExists(inner, ctx, attrs)
		if err != nil {
			return nil, "", err
		}
		return val, strings.TrimSpace(rest), nil
	}
	if looksLikeIfNotExistsTypo(expr) {
		return nil, "", invalidIfNotExistsFunctionName(expr)
	}
	token, rest := readSetOperandToken(expr)
	if token == "" {
		return nil, "", fmt.Errorf("invalid SET assignment")
	}
	if strings.HasPrefix(token, ":") {
		val, err := ctx.resolveValueUpdate(token)
		if err != nil {
			return nil, "", err
		}
		return val, strings.TrimSpace(rest), nil
	}
	attr, err := ctx.resolveAttr(token)
	if err != nil {
		return nil, "", err
	}
	raw, ok := attrs[attr]
	if !ok {
		return nil, "", fmt.Errorf("The provided expression refers to an attribute that does not exist in the item")
	}
	return append(json.RawMessage(nil), raw...), strings.TrimSpace(rest), nil
}

func parseIfNotExistsCall(expr string) (inner, rest string, err error) {
	if !isIfNotExistsCall(expr) {
		if looksLikeIfNotExistsTypo(expr) {
			return "", "", invalidIfNotExistsFunctionName(expr)
		}
		return "", "", fmt.Errorf("invalid SET assignment")
	}
	open := strings.Index(expr, "(")
	inner, after, ok := extractParenthesesContent(expr[open:])
	if !ok {
		return "", "", fmt.Errorf("invalid SET assignment")
	}
	return inner, strings.TrimSpace(after), nil
}

func extractParenthesesContent(s string) (inner, rest string, ok bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "(") {
		return "", "", false
	}
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return strings.TrimSpace(s[1:i]), strings.TrimSpace(s[i+1:]), true
			}
		}
	}
	return "", "", false
}

func evalIfNotExists(args string, ctx expressionContext, attrs map[string]json.RawMessage) (json.RawMessage, error) {
	parts := splitTopLevelCommas(args)
	argCount := len(parts)
	if argCount == 1 && strings.TrimSpace(parts[0]) == "" {
		argCount = 0
	}
	if argCount != 2 {
		return nil, invalidUpdateExpression(fmt.Sprintf("Incorrect number of operands for operator or function; operator or function: if_not_exists, number of operands: %d", argCount))
	}
	pathToken := strings.TrimSpace(parts[0])
	if strings.HasPrefix(pathToken, ":") {
		return nil, invalidUpdateExpression("Operator or function requires a document path; operator or function: if_not_exists")
	}
	if strings.HasPrefix(pathToken, ifNotExistsFn) || strings.Contains(pathToken, "+") || strings.Contains(pathToken, "-") {
		return nil, invalidUpdateExpression("Operator or function requires a document path; operator or function: if_not_exists")
	}
	if err := validateDocumentPathToken(pathToken, ctx); err != nil {
		return nil, err
	}
	attrName, err := ctx.resolveAttr(pathToken)
	if err != nil {
		return nil, err
	}
	if raw, ok := attrs[attrName]; ok {
		return append(json.RawMessage(nil), raw...), nil
	}
	return evaluateSetExpression(parts[1], ctx, attrs)
}

func validateSetExpression(expr string, ctx expressionContext) error {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return fmt.Errorf("invalid SET assignment")
	}
	return validateSetAdditive(expr, ctx)
}

func validateSetAdditive(expr string, ctx expressionContext) error {
	rest, err := advanceSetFactorSyntax(expr, ctx)
	if err != nil {
		return err
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return nil
	}
	if !strings.HasPrefix(rest, "+") && !strings.HasPrefix(rest, "-") {
		return syntaxUpdateExpressionError("+", nearContext(expr, rest))
	}
	rest = strings.TrimSpace(rest[1:])
	rest, err = advanceSetFactorSyntax(rest, ctx)
	if err != nil {
		return err
	}
	if strings.TrimSpace(rest) != "" {
		token := "+"
		if idx := strings.IndexAny(rest, "+-"); idx >= 0 {
			token = rest[idx : idx+1]
		}
		return syntaxUpdateExpressionError(token, nearContext(expr, rest))
	}
	return nil
}

func advanceSetFactorSyntax(expr string, ctx expressionContext) (string, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return "", fmt.Errorf("invalid SET assignment")
	}
	if err := rejectAlternateIfNotExistsCasing(expr); err != nil {
		return "", err
	}
	if strings.HasPrefix(expr, ifNotExistsFn) {
		if !isIfNotExistsCall(expr) {
			if looksLikeIfNotExistsTypo(expr) {
				return "", invalidIfNotExistsFunctionName(expr)
			}
			return "", fmt.Errorf("invalid SET assignment")
		}
		open := strings.Index(expr, "(")
		inner, after, ok := extractParenthesesContent(expr[open:])
		if !ok {
			return "", fmt.Errorf("invalid SET assignment")
		}
		if err := validateIfNotExists(inner, ctx); err != nil {
			return "", err
		}
		return strings.TrimSpace(after), nil
	}
	if looksLikeIfNotExistsTypo(expr) {
		return "", invalidIfNotExistsFunctionName(expr)
	}
	token, rest := readSetOperandToken(expr)
	if token == "" {
		return "", fmt.Errorf("invalid SET assignment")
	}
	if strings.HasPrefix(token, ":") {
		if _, err := ctx.resolveValueUpdate(token); err != nil {
			return "", err
		}
	} else if err := validateDocumentPathToken(token, ctx); err != nil {
		return "", err
	}
	return strings.TrimSpace(rest), nil
}

func validateIfNotExists(args string, ctx expressionContext) error {
	parts := splitTopLevelCommas(args)
	argCount := len(parts)
	if argCount == 1 && strings.TrimSpace(parts[0]) == "" {
		argCount = 0
	}
	if argCount != 2 {
		return invalidUpdateExpression(fmt.Sprintf("Incorrect number of operands for operator or function; operator or function: if_not_exists, number of operands: %d", argCount))
	}
	pathToken := strings.TrimSpace(parts[0])
	if strings.HasPrefix(pathToken, ":") {
		return invalidUpdateExpression("Operator or function requires a document path; operator or function: if_not_exists")
	}
	if strings.HasPrefix(pathToken, ifNotExistsFn) || strings.Contains(pathToken, "+") || strings.Contains(pathToken, "-") {
		return invalidUpdateExpression("Operator or function requires a document path; operator or function: if_not_exists")
	}
	if err := validateDocumentPathToken(pathToken, ctx); err != nil {
		return err
	}
	return validateSetExpression(parts[1], ctx)
}

func rejectAlternateIfNotExistsCasing(expr string) error {
	lower := strings.ToLower(expr)
	if !strings.HasPrefix(lower, ifNotExistsFn) || strings.HasPrefix(expr, ifNotExistsFn) {
		return nil
	}
	end := len(expr)
	if i := strings.Index(expr, "("); i >= 0 {
		end = i
	}
	fn := strings.TrimSpace(expr[:end])
	if fn == "" {
		fn = ifNotExistsFn
	}
	return invalidUpdateExpression(fmt.Sprintf("Invalid function name; function: %s", fn))
}

func isIfNotExistsCall(expr string) bool {
	if !strings.HasPrefix(expr, ifNotExistsFn) {
		return false
	}
	rest := expr[len(ifNotExistsFn):]
	rest = strings.TrimLeft(rest, " \t")
	return strings.HasPrefix(rest, "(")
}

func looksLikeIfNotExistsTypo(expr string) bool {
	if !strings.HasPrefix(expr, ifNotExistsFn) {
		return false
	}
	return !isIfNotExistsCall(expr)
}

func invalidIfNotExistsFunctionName(expr string) error {
	end := len(expr)
	if i := strings.Index(expr, "("); i >= 0 {
		end = i
	}
	fn := strings.TrimSpace(expr[:end])
	if fn == "" {
		fn = ifNotExistsFn
	}
	return invalidUpdateExpression(fmt.Sprintf("Invalid function name; function: %s", fn))
}

func validateDocumentPathToken(token string, ctx expressionContext) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return errInvalidDocumentPathForUpdate()
	}
	if strings.ContainsAny(token, ".[]()") {
		return errInvalidDocumentPathForUpdate()
	}
	if strings.HasPrefix(token, ":") {
		return errInvalidDocumentPathForUpdate()
	}
	if strings.HasPrefix(token, ifNotExistsFn) {
		return errInvalidDocumentPathForUpdate()
	}
	if _, err := ctx.resolveAttr(token); err != nil {
		return err
	}
	return nil
}

func errInvalidDocumentPathForUpdate() error {
	return fmt.Errorf("The document path provided in the update expression is invalid for update")
}

func invalidUpdateExpression(msg string) error {
	if strings.HasPrefix(msg, "Invalid UpdateExpression: ") {
		return fmt.Errorf("%s", msg)
	}
	return fmt.Errorf("Invalid UpdateExpression: %s", msg)
}

func syntaxUpdateExpressionError(token, near string) error {
	if near == "" {
		return invalidUpdateExpression(fmt.Sprintf("Syntax error; token: %q", token))
	}
	return invalidUpdateExpression(fmt.Sprintf("Syntax error; token: %q, near: %q", token, near))
}

func nearContext(_ string, rest string) string {
	rest = strings.TrimSpace(rest)
	if len(rest) > 24 {
		return rest[:24]
	}
	return rest
}

func readSetOperandToken(expr string) (token, rest string) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return "", ""
	}
	end := 0
	for end < len(expr) && expr[end] != ' ' && expr[end] != '+' && expr[end] != '-' && expr[end] != ')' {
		end++
	}
	return expr[:end], expr[end:]
}

func combineSetNumbers(left, right json.RawMessage, op rune) (json.RawMessage, error) {
	leftType, err := attributeWireType(left)
	if err != nil || leftType != "N" {
		return nil, fmt.Errorf("An operand in the update expression has an incorrect data type")
	}
	rightType, err := attributeWireType(right)
	if err != nil || rightType != "N" {
		return nil, fmt.Errorf("An operand in the update expression has an incorrect data type")
	}
	switch op {
	case '+':
		return addNumberAttributes(left, right)
	case '-':
		return subtractNumberAttributes(left, right)
	default:
		return nil, fmt.Errorf("An operand in the update expression has an incorrect data type")
	}
}

func subtractNumberAttributes(existing, delta json.RawMessage) (json.RawMessage, error) {
	base, err := numberAttributeValue(existing)
	if err != nil {
		return nil, fmt.Errorf("An operand in the update expression has an incorrect data type")
	}
	d, err := numberAttributeValue(delta)
	if err != nil {
		return nil, fmt.Errorf("An operand in the update expression has an incorrect data type")
	}
	diff := new(big.Rat).Sub(base, d)
	return marshalNumberAttribute(diff), nil
}

func (c expressionContext) resolveValueUpdate(token string) (json.RawMessage, error) {
	val, err := c.resolveValue(token)
	if err != nil {
		if strings.Contains(err.Error(), "undefined ExpressionAttributeValue") {
			return nil, invalidUpdateExpression(fmt.Sprintf("An expression attribute value used in expression is not defined; attribute value: %s", token))
		}
		return nil, err
	}
	return val, nil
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
	s := formatRatAsNumber(n)
	raw, _ := json.Marshal(map[string]string{"N": s})
	return raw
}

func formatRatAsNumber(n *big.Rat) string {
	if n == nil || n.Sign() == 0 {
		return "0"
	}
	if n.IsInt() {
		return n.Num().String()
	}
	s := n.FloatString(38)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	if s == "" || s == "-0" {
		return "0"
	}
	return s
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
