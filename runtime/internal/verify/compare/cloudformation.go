package compare

import (
	"encoding/json"
	"fmt"
	"sort"
)

type cfnStackView struct {
	StackName   string            `json:"StackName"`
	StackStatus string            `json:"StackStatus"`
	Parameters  map[string]string `json:"Parameters,omitempty"`
}

type cfnValidateView struct {
	Capabilities []string `json:"Capabilities"`
	Description  string   `json:"Description,omitempty"`
}

// EqualCloudFormation compares normalized CloudFormation JSON blobs.
func EqualCloudFormation(a, b []byte) (bool, string) {
	ok, diff, _ := EqualCloudFormationWithDetail(a, b)
	return ok, diff
}

// EqualCloudFormationWithDetail compares normalized CloudFormation JSON and returns the first field diff.
func EqualCloudFormationWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	var rawA, rawB map[string]any
	if err := json.Unmarshal(a, &rawA); err != nil {
		return false, "aws json", nil
	}
	if err := json.Unmarshal(b, &rawB); err != nil {
		return false, "simulith json", nil
	}

	nA, kindA := normalizeCFN(rawA)
	nB, kindB := normalizeCFN(rawB)
	if kindA != kindB {
		return false, fmt.Sprintf("kind mismatch: aws=%s simulith=%s", kindA, kindB), &FieldDiff{Path: "kind", AWS: kindA, Simulith: kindB}
	}

	ja, _ := json.Marshal(nA)
	jb, _ := json.Marshal(nB)
	if string(ja) == string(jb) {
		return true, "", nil
	}
	return false, fmt.Sprintf("aws: %s\nsimulith: %s", ja, jb), &FieldDiff{Path: kindA, AWS: string(ja), Simulith: string(jb)}
}

func normalizeCFN(raw map[string]any) (any, string) {
	if stacks, ok := raw["Stacks"].([]any); ok && len(stacks) > 0 {
		if stack, ok := stacks[0].(map[string]any); ok {
			view := cfnStackView{
				StackName:   stringField(stack, "StackName"),
				StackStatus: stringField(stack, "StackStatus"),
			}
			if params, ok := stack["Parameters"].([]any); ok {
				view.Parameters = map[string]string{}
				for _, item := range params {
					if p, ok := item.(map[string]any); ok {
						view.Parameters[stringField(p, "ParameterKey")] = stringField(p, "ParameterValue")
					}
				}
			}
			return view, "stack"
		}
	}
	if caps, ok := raw["Capabilities"].([]any); ok {
		view := cfnValidateView{Description: stringField(raw, "Description")}
		for _, c := range caps {
			if s, ok := c.(string); ok {
				view.Capabilities = append(view.Capabilities, s)
			}
		}
		sort.Strings(view.Capabilities)
		return view, "validate"
	}
	return raw, "unknown"
}

func stringField(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}
