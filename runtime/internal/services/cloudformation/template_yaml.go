package cloudformation

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// decodeCFNYAML parses a CloudFormation YAML template into a JSON-like tree.
// Short tags (!Ref, !GetAtt, !Sub, !If, …) become the long-form maps the
// intrinsic evaluator already walks.
func decodeCFNYAML(body string) (any, error) {
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(body), &node); err != nil {
		return nil, err
	}
	return decodeCFNNode(&node)
}

func decodeCFNNode(n *yaml.Node) (any, error) {
	if n == nil {
		return nil, nil
	}
	if n.Kind == yaml.DocumentNode {
		if len(n.Content) == 0 {
			return nil, nil
		}
		return decodeCFNNode(n.Content[0])
	}
	if n.Kind == yaml.AliasNode {
		return decodeCFNNode(n.Alias)
	}
	if mapped, ok, err := decodeCFNTag(n); ok || err != nil {
		return mapped, err
	}
	switch n.Kind {
	case yaml.MappingNode:
		if len(n.Content)%2 != 0 {
			return nil, fmt.Errorf("invalid YAML map at line %d", n.Line)
		}
		out := make(map[string]any, len(n.Content)/2)
		for i := 0; i < len(n.Content); i += 2 {
			keyNode := n.Content[i]
			keyVal, err := decodeCFNNode(keyNode)
			if err != nil {
				return nil, err
			}
			key, ok := keyVal.(string)
			if !ok {
				key = fmt.Sprint(keyVal)
			}
			val, err := decodeCFNNode(n.Content[i+1])
			if err != nil {
				return nil, err
			}
			out[key] = val
		}
		return out, nil
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, child := range n.Content {
			val, err := decodeCFNNode(child)
			if err != nil {
				return nil, err
			}
			out = append(out, val)
		}
		return out, nil
	case yaml.ScalarNode:
		return decodeCFNScalar(n), nil
	default:
		return nil, fmt.Errorf("unsupported YAML node at line %d", n.Line)
	}
}

func decodeCFNTag(n *yaml.Node) (any, bool, error) {
	tag := n.Tag
	if tag == "" || strings.HasPrefix(tag, "!!") || tag == "!" {
		return nil, false, nil
	}
	if !strings.HasPrefix(tag, "!") {
		return nil, false, nil
	}
	name := strings.TrimPrefix(tag, "!")
	key := "Fn::" + name
	if name == "Ref" || name == "Condition" {
		key = name
	}
	inner, err := decodeCFNNodeUntagged(n)
	if err != nil {
		return nil, true, err
	}
	return map[string]any{key: inner}, true, nil
}

func decodeCFNNodeUntagged(n *yaml.Node) (any, error) {
	clone := *n
	clone.Tag = ""
	return decodeCFNNode(&clone)
}

func decodeCFNScalar(n *yaml.Node) any {
	switch n.Tag {
	case "!!int":
		var i int64
		if err := n.Decode(&i); err == nil {
			return float64(i)
		}
	case "!!float":
		var f float64
		if err := n.Decode(&f); err == nil {
			return f
		}
	case "!!bool":
		var b bool
		if err := n.Decode(&b); err == nil {
			return b
		}
	case "!!null":
		return nil
	}
	return n.Value
}
