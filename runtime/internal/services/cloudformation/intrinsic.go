package cloudformation

import (
	"context"
	"fmt"
	"strings"
)

// cfnAbsent is the AWS::NoValue sentinel. Callers drop keys and list items
// that evaluate to it.
type cfnAbsent struct{}

func (cfnAbsent) String() string { return "" }

var cfnNoValue cfnAbsent

func isAbsent(v any) bool {
	_, ok := v.(cfnAbsent)
	return ok
}

// EvalContext holds Ref/GetAtt resolution state during provisioning.
type EvalContext struct {
	Ctx                context.Context
	Parameters         map[string]string
	Physical           map[string]string
	Attributes         map[string]map[string]string
	Conditions         map[string]any
	NoOp               map[string]bool
	resolvedConditions map[string]bool
}

func (c *EvalContext) attr(logicalID, key string) (string, bool) {
	if c.Attributes == nil {
		return "", false
	}
	m, ok := c.Attributes[logicalID]
	if !ok {
		return "", false
	}
	v, ok := m[key]
	return v, ok
}

func (c *EvalContext) setAttr(logicalID, key, value string) {
	if c.Attributes == nil {
		c.Attributes = map[string]map[string]string{}
	}
	if c.Attributes[logicalID] == nil {
		c.Attributes[logicalID] = map[string]string{}
	}
	c.Attributes[logicalID][key] = value
}

// Evaluate resolves CloudFormation intrinsics in v (subset).
func (c *EvalContext) Evaluate(v any) (any, error) {
	switch t := v.(type) {
	case nil:
		return nil, nil
	case string:
		return t, nil
	case float64, bool:
		return t, nil
	case []any:
		out := make([]any, 0, len(t))
		for _, item := range t {
			ev, err := c.Evaluate(item)
			if err != nil {
				return nil, err
			}
			if isAbsent(ev) {
				continue
			}
			out = append(out, ev)
		}
		return out, nil
	case map[string]any:
		if len(t) == 1 {
			for fn, arg := range t {
				switch fn {
				case "Ref":
					return c.evalRef(arg)
				case "Fn::GetAtt":
					return c.evalGetAtt(arg)
				case "Fn::Sub":
					return c.evalSub(arg)
				case "Fn::Join":
					return c.evalJoin(arg)
				case "Fn::If":
					return c.evalIf(arg)
				case "Fn::Equals":
					return c.evalEquals(arg)
				case "Fn::Not":
					return c.evalNot(arg)
				case "Fn::And":
					return c.evalAnd(arg)
				case "Fn::Or":
					return c.evalOr(arg)
				case "Condition":
					return c.evalConditionRef(arg)
				}
			}
		}
		out := make(map[string]any, len(t))
		for k, val := range t {
			ev, err := c.Evaluate(val)
			if err != nil {
				return nil, err
			}
			if isAbsent(ev) {
				continue
			}
			out[k] = ev
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported template value type %T", v)
	}
}

func (c *EvalContext) evalRef(arg any) (any, error) {
	name, ok := arg.(string)
	if !ok || name == "" {
		return "", fmt.Errorf("Ref expects string")
	}
	if name == "AWS::NoValue" {
		return cfnNoValue, nil
	}
	if v, ok := c.Parameters[name]; ok {
		return v, nil
	}
	if v, ok := c.Physical[name]; ok {
		return v, nil
	}
	switch name {
	case "AWS::Region":
		return c.region(), nil
	case "AWS::AccountId":
		return c.account(), nil
	case "AWS::StackName":
		return c.stackName(), nil
	case "AWS::Partition":
		return "aws", nil
	case "AWS::URLSuffix":
		return "amazonaws.com", nil
	}
	return "", fmt.Errorf("Ref unresolved: %s", name)
}

func (c *EvalContext) region() string {
	if c != nil && c.Parameters != nil {
		if v := c.Parameters["__Region"]; v != "" {
			return v
		}
	}
	return "us-east-1"
}

func (c *EvalContext) account() string {
	if c != nil && c.Parameters != nil {
		if v := c.Parameters["__AccountID"]; v != "" {
			return v
		}
	}
	return defaultAccountID
}

func (c *EvalContext) stackName() string {
	if c != nil && c.Parameters != nil {
		return c.Parameters["__StackName"]
	}
	return ""
}

func (c *EvalContext) evalGetAtt(arg any) (string, error) {
	var logicalID, attr string
	switch t := arg.(type) {
	case string:
		parts := strings.SplitN(t, ".", 2)
		if len(parts) != 2 {
			return "", fmt.Errorf("Fn::GetAtt string must be LogicalId.Attribute")
		}
		logicalID, attr = parts[0], parts[1]
	case []any:
		if len(t) != 2 {
			return "", fmt.Errorf("Fn::GetAtt array must have 2 elements")
		}
		id, ok := t[0].(string)
		if !ok {
			return "", fmt.Errorf("Fn::GetAtt logical id must be string")
		}
		logicalID = id
		switch a := t[1].(type) {
		case string:
			attr = a
		default:
			return "", fmt.Errorf("Fn::GetAtt attribute must be string")
		}
	default:
		return "", fmt.Errorf("Fn::GetAtt invalid argument")
	}
	if v, ok := c.attr(logicalID, attr); ok {
		return v, nil
	}
	if attr == "Arn" {
		if v, ok := c.Physical[logicalID]; ok {
			return v, nil
		}
	}
	if c != nil && c.NoOp[logicalID] {
		if v, ok := c.Physical[logicalID]; ok {
			return v, nil
		}
	}
	return "", fmt.Errorf("Fn::GetAtt unresolved: %s.%s", logicalID, attr)
}

func (c *EvalContext) conditionTrue(name string) (bool, error) {
	if c != nil && c.resolvedConditions != nil {
		if v, ok := c.resolvedConditions[name]; ok {
			return v, nil
		}
	}
	raw, ok := c.Conditions[name]
	if !ok {
		return false, fmt.Errorf("unknown condition %s", name)
	}
	ev, err := c.Evaluate(raw)
	if err != nil {
		return false, err
	}
	b, ok := ev.(bool)
	if !ok {
		return false, fmt.Errorf("condition %s did not resolve to bool", name)
	}
	if c.resolvedConditions == nil {
		c.resolvedConditions = map[string]bool{}
	}
	c.resolvedConditions[name] = b
	return b, nil
}

func (c *EvalContext) evalConditionRef(arg any) (bool, error) {
	name, ok := arg.(string)
	if !ok || name == "" {
		return false, fmt.Errorf("Condition expects string")
	}
	return c.conditionTrue(name)
}

func (c *EvalContext) evalIf(arg any) (any, error) {
	arr, ok := arg.([]any)
	if !ok || len(arr) != 3 {
		return nil, fmt.Errorf("Fn::If expects [condition, true, false]")
	}
	name, ok := arr[0].(string)
	if !ok || name == "" {
		return nil, fmt.Errorf("Fn::If condition name must be string")
	}
	pass, err := c.conditionTrue(name)
	if err != nil {
		return nil, err
	}
	if pass {
		return c.Evaluate(arr[1])
	}
	return c.Evaluate(arr[2])
}

func (c *EvalContext) evalEquals(arg any) (bool, error) {
	arr, ok := arg.([]any)
	if !ok || len(arr) != 2 {
		return false, fmt.Errorf("Fn::Equals expects 2 elements")
	}
	left, err := c.Evaluate(arr[0])
	if err != nil {
		return false, err
	}
	right, err := c.Evaluate(arr[1])
	if err != nil {
		return false, err
	}
	return fmt.Sprint(left) == fmt.Sprint(right), nil
}

func (c *EvalContext) evalNot(arg any) (bool, error) {
	arr, ok := arg.([]any)
	if !ok || len(arr) != 1 {
		return false, fmt.Errorf("Fn::Not expects 1 element")
	}
	ev, err := c.Evaluate(arr[0])
	if err != nil {
		return false, err
	}
	b, ok := ev.(bool)
	if !ok {
		return false, fmt.Errorf("Fn::Not expects a boolean")
	}
	return !b, nil
}

func (c *EvalContext) evalAnd(arg any) (bool, error) {
	arr, ok := arg.([]any)
	if !ok || len(arr) == 0 {
		return false, fmt.Errorf("Fn::And expects a list")
	}
	for _, item := range arr {
		ev, err := c.Evaluate(item)
		if err != nil {
			return false, err
		}
		b, ok := ev.(bool)
		if !ok {
			return false, fmt.Errorf("Fn::And expects booleans")
		}
		if !b {
			return false, nil
		}
	}
	return true, nil
}

func (c *EvalContext) evalOr(arg any) (bool, error) {
	arr, ok := arg.([]any)
	if !ok || len(arr) == 0 {
		return false, fmt.Errorf("Fn::Or expects a list")
	}
	for _, item := range arr {
		ev, err := c.Evaluate(item)
		if err != nil {
			return false, err
		}
		b, ok := ev.(bool)
		if !ok {
			return false, fmt.Errorf("Fn::Or expects booleans")
		}
		if b {
			return true, nil
		}
	}
	return false, nil
}

func (c *EvalContext) evalSub(arg any) (string, error) {
	switch t := arg.(type) {
	case string:
		return c.subString(t, nil)
	case []any:
		if len(t) == 0 {
			return "", fmt.Errorf("Fn::Sub expects string or [string, map]")
		}
		template, ok := t[0].(string)
		if !ok {
			return "", fmt.Errorf("Fn::Sub template must be string")
		}
		var vars map[string]string
		if len(t) > 1 {
			if m, ok := t[1].(map[string]any); ok {
				vars = map[string]string{}
				for k, v := range m {
					ev, err := c.Evaluate(v)
					if err != nil {
						return "", err
					}
					vars[k] = fmt.Sprint(ev)
				}
			}
		}
		return c.subString(template, vars)
	default:
		return "", fmt.Errorf("Fn::Sub invalid argument")
	}
}

func (c *EvalContext) subString(template string, vars map[string]string) (string, error) {
	out := template
	for {
		start := strings.Index(out, "${")
		if start < 0 {
			break
		}
		end := strings.Index(out[start:], "}")
		if end < 0 {
			break
		}
		end = start + end
		token := out[start+2 : end]
		var replacement string
		if vars != nil {
			if v, ok := vars[token]; ok {
				replacement = v
			}
		}
		if replacement == "" {
			ev, err := c.evalRef(token)
			if err != nil {
				if v, ok := c.attr(token, "Arn"); ok {
					replacement = v
				} else {
					return "", err
				}
			} else {
				replacement = fmt.Sprint(ev)
			}
		}
		out = out[:start] + replacement + out[end+1:]
	}
	return out, nil
}

func (c *EvalContext) evalJoin(arg any) (string, error) {
	arr, ok := arg.([]any)
	if !ok || len(arr) != 2 {
		return "", fmt.Errorf("Fn::Join expects [delimiter, parts]")
	}
	delim, ok := arr[0].(string)
	if !ok {
		return "", fmt.Errorf("Fn::Join delimiter must be string")
	}
	partsRaw, ok := arr[1].([]any)
	if !ok {
		return "", fmt.Errorf("Fn::Join parts must be array")
	}
	var b strings.Builder
	for i, p := range partsRaw {
		ev, err := c.Evaluate(p)
		if err != nil {
			return "", err
		}
		if i > 0 {
			b.WriteString(delim)
		}
		b.WriteString(fmt.Sprint(ev))
	}
	return b.String(), nil
}

func evalString(c *EvalContext, v any) (string, error) {
	ev, err := c.Evaluate(v)
	if err != nil {
		return "", err
	}
	if ev == nil {
		return "", nil
	}
	return fmt.Sprint(ev), nil
}

func evalStringMap(c *EvalContext, v any) (map[string]string, error) {
	ev, err := c.Evaluate(v)
	if err != nil {
		return nil, err
	}
	m, ok := ev.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected object map")
	}
	out := make(map[string]string, len(m))
	for k, val := range m {
		out[k] = fmt.Sprint(val)
	}
	return out, nil
}
