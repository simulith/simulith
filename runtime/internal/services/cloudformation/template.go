package cloudformation

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Template is a parsed CloudFormation template (JSON or YAML subset).
type Template struct {
	Description string
	Parameters  []TemplateParameter
	Conditions  map[string]any
	Resources   map[string]ResourceDefinition
	Outputs     map[string]TemplateOutput
}

// TemplateOutput is one Outputs entry.
type TemplateOutput struct {
	Value       any
	Description string
}

// TemplateParameter is one Parameters entry from the template document.
type TemplateParameter struct {
	Key         string
	Default     string
	Description string
	NoEcho      bool
}

// ResourceDefinition is one Resources entry.
type ResourceDefinition struct {
	Type       string
	Properties map[string]any
	DependsOn  []string
	Condition  string
}

// ParseTemplate parses a JSON or YAML CloudFormation template body.
// JSON is detected by a leading `{`. Other template-shaped bodies are YAML,
// including CDK synth output and short-form tags such as !Ref.
func ParseTemplate(body string) (*Template, error) {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return nil, fmt.Errorf("invalid template JSON: empty body")
	}
	var raw any
	if strings.HasPrefix(trimmed, "{") {
		if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
			return nil, fmt.Errorf("invalid template JSON: %w", err)
		}
	} else if looksLikeYAML(trimmed) {
		decoded, err := decodeCFNYAML(trimmed)
		if err != nil {
			return nil, fmt.Errorf("invalid template YAML: %w", err)
		}
		raw = decoded
	} else {
		return nil, fmt.Errorf("invalid template JSON: expected an object")
	}
	return templateFromRaw(raw)
}

func looksLikeYAML(body string) bool {
	return strings.HasPrefix(body, "---") || strings.Contains(body, ":") || strings.Contains(body, "\n")
}

func templateFromRaw(raw any) (*Template, error) {
	doc, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("invalid template JSON: expected an object")
	}
	encoded, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("invalid template JSON: %w", err)
	}
	var parsed struct {
		Description string `json:"Description"`
		Parameters  map[string]struct {
			Type        string `json:"Type"`
			Default     any    `json:"Default"`
			Description string `json:"Description"`
			NoEcho      bool   `json:"NoEcho"`
		} `json:"Parameters"`
		Conditions map[string]any `json:"Conditions"`
		Resources  map[string]struct {
			Type       string         `json:"Type"`
			Properties map[string]any `json:"Properties"`
			DependsOn  any            `json:"DependsOn"`
			Condition  string         `json:"Condition"`
		} `json:"Resources"`
		Outputs map[string]struct {
			Value       any    `json:"Value"`
			Description string `json:"Description"`
		} `json:"Outputs"`
	}
	if err := json.Unmarshal(encoded, &parsed); err != nil {
		return nil, fmt.Errorf("invalid template JSON: %w", err)
	}
	rawStruct := parsed
	out := &Template{
		Description: rawStruct.Description,
		Conditions:  rawStruct.Conditions,
		Resources:   map[string]ResourceDefinition{},
	}
	if len(rawStruct.Parameters) > 0 {
		out.Parameters = make([]TemplateParameter, 0, len(rawStruct.Parameters))
		for key, def := range rawStruct.Parameters {
			out.Parameters = append(out.Parameters, TemplateParameter{
				Key:         key,
				Default:     parameterDefaultString(def.Default),
				Description: def.Description,
				NoEcho:      def.NoEcho,
			})
		}
		sort.Slice(out.Parameters, func(i, j int) bool {
			return out.Parameters[i].Key < out.Parameters[j].Key
		})
	}
	if len(rawStruct.Outputs) > 0 {
		out.Outputs = make(map[string]TemplateOutput, len(rawStruct.Outputs))
		for name, def := range rawStruct.Outputs {
			out.Outputs[name] = TemplateOutput{Value: def.Value, Description: def.Description}
		}
	}
	if len(rawStruct.Resources) == 0 {
		return out, nil
	}
	out.Resources = make(map[string]ResourceDefinition, len(rawStruct.Resources))
	for name, def := range rawStruct.Resources {
		if def.Type == "" {
			return nil, fmt.Errorf("resource %q missing Type", name)
		}
		out.Resources[name] = ResourceDefinition{
			Type:       def.Type,
			Properties: def.Properties,
			DependsOn:  normalizeDependsOn(def.DependsOn),
			Condition:  strings.TrimSpace(def.Condition),
		}
	}
	return out, nil
}

func parameterDefaultString(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return fmt.Sprintf("%d", int64(t))
		}
		return fmt.Sprintf("%g", t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprint(t)
		}
		return string(b)
	}
}

func normalizeDependsOn(v any) []string {
	switch t := v.(type) {
	case nil:
		return nil
	case string:
		if t == "" {
			return nil
		}
		return []string{t}
	case []any:
		var out []string
		for _, item := range t {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

// SortResources returns logical IDs in dependency order (creates).
func SortResources(t *Template) ([]string, error) {
	if t == nil || len(t.Resources) == 0 {
		return nil, nil
	}
	inDegree := make(map[string]int, len(t.Resources))
	edges := make(map[string][]string, len(t.Resources))
	for name := range t.Resources {
		inDegree[name] = 0
	}
	for name, def := range t.Resources {
		deps := append([]string(nil), def.DependsOn...)
		for _, ref := range resourceReferences(def.Properties) {
			if ref == name {
				continue
			}
			if _, ok := t.Resources[ref]; !ok {
				continue
			}
			deps = append(deps, ref)
		}
		deps = uniqueStrings(deps)
		for _, dep := range deps {
			edges[dep] = append(edges[dep], name)
			inDegree[name]++
		}
	}
	var queue []string
	for name, deg := range inDegree {
		if deg == 0 {
			queue = append(queue, name)
		}
	}
	sort.Strings(queue)
	var order []string
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		order = append(order, cur)
		for _, next := range edges[cur] {
			inDegree[next]--
			if inDegree[next] == 0 {
				queue = append(queue, next)
				sort.Strings(queue)
			}
		}
	}
	if len(order) != len(t.Resources) {
		return nil, fmt.Errorf("template has cyclic DependsOn")
	}
	return order, nil
}

var pseudoRefParams = map[string]struct{}{
	"AWS::Region":    {},
	"AWS::AccountId": {},
	"AWS::StackName": {},
	"AWS::Partition": {},
	"AWS::URLSuffix": {},
	"AWS::NoValue":   {},
}

func resourceReferences(v any) []string {
	var refs []string
	collectResourceReferences(v, &refs)
	return uniqueStrings(refs)
}

func collectResourceReferences(v any, refs *[]string) {
	switch t := v.(type) {
	case map[string]any:
		if ref, ok := t["Ref"]; ok {
			if s, ok := ref.(string); ok {
				if _, pseudo := pseudoRefParams[s]; !pseudo {
					*refs = append(*refs, s)
				}
			}
		}
		if ga, ok := t["Fn::GetAtt"]; ok {
			if s, ok := ga.(string); ok {
				if id := strings.SplitN(s, ".", 2)[0]; id != "" {
					*refs = append(*refs, id)
				}
			} else if arr, ok := ga.([]any); ok && len(arr) > 0 {
				if s, ok := arr[0].(string); ok && s != "" {
					*refs = append(*refs, s)
				}
			}
		}
		for _, child := range t {
			collectResourceReferences(child, refs)
		}
	case []any:
		for _, item := range t {
			collectResourceReferences(item, refs)
		}
	}
}

func uniqueStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	sort.Strings(in)
	out := in[:0]
	var prev string
	for _, s := range in {
		if s == prev {
			continue
		}
		out = append(out, s)
		prev = s
	}
	return out
}

func reverseStrings(in []string) []string {
	out := append([]string(nil), in...)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}
