package compare

import (
	"encoding/json"
	"sort"
)

// IAMIgnoreKeys are stripped for IAM parity comparison.
var IAMIgnoreKeys = []string{
	"Arn",
	"RoleId",
	"PolicyId",
	"CreateDate",
	"UpdateDate",
	"RoleLastUsed",
	"DefaultVersionId",
	"AttachmentCount",
	"IsAttachable",
	"PermissionsBoundaryUsageCount",
	"Tags",
	"PolicyVersion",
}

func sortIAMListArrays(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	sortIAMListInValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortIAMListInValue(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if list, ok := m["AttachedPolicies"].([]any); ok {
		sort.Slice(list, func(i, j int) bool {
			ni, _ := list[i].(map[string]any)["PolicyName"].(string)
			nj, _ := list[j].(map[string]any)["PolicyName"].(string)
			return ni < nj
		})
		m["AttachedPolicies"] = list
	}
}

// NormalizeIAM prepares IAM SDK JSON for parity comparison.
func NormalizeIAM(data []byte) ([]byte, error) {
	sorted, err := sortIAMListArrays(data)
	if err != nil {
		return nil, err
	}
	keys := append(append([]string{}, DefaultIgnoreKeys...), IAMIgnoreKeys...)
	stripped, err := StripKeys(sorted, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualIAM compares normalized IAM JSON blobs.
func EqualIAM(a, b []byte) (bool, string) {
	ok, diff, _ := EqualIAMWithDetail(a, b)
	return ok, diff
}

// EqualIAMWithDetail compares normalized IAM JSON and returns the first field diff.
func EqualIAMWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeIAM(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeIAM(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
