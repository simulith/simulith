package compare

import (
	"encoding/json"
	"sort"
)

// SSMIgnoreKeys are stripped for SSM parity comparison (volatile or account-specific fields).
var SSMIgnoreKeys = []string{
	"ARN",
	"Version",
	"LastModifiedDate",
	"LastModifiedUser",
	"DataType",
	"Tier",
	"Policies",
	"KeyId",
	"Selector",
	"SourceResult",
}

// SortParametersArrays sorts Parameters slices in SSM responses by Name for stable comparison.
func SortParametersArrays(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	sortParametersInValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortParametersInValue(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if params, ok := m["Parameters"].([]any); ok {
		sort.Slice(params, func(i, j int) bool {
			ni, _ := params[i].(map[string]any)["Name"].(string)
			nj, _ := params[j].(map[string]any)["Name"].(string)
			return ni < nj
		})
		m["Parameters"] = params
	}
}

// NormalizeSSM prepares SSM SDK JSON for parity comparison.
func NormalizeSSM(data []byte) ([]byte, error) {
	sorted, err := SortParametersArrays(data)
	if err != nil {
		return nil, err
	}
	keys := append(append([]string{}, DefaultIgnoreKeys...), SSMIgnoreKeys...)
	stripped, err := StripKeys(sorted, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualSSM compares normalized SSM JSON blobs.
func EqualSSM(a, b []byte) (bool, string) {
	ok, diff, _ := EqualSSMWithDetail(a, b)
	return ok, diff
}

// EqualSSMWithDetail compares normalized SSM JSON and returns the first field diff.
func EqualSSMWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeSSM(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeSSM(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
