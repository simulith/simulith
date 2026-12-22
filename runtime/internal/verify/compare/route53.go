package compare

import (
	"encoding/json"
	"sort"
)

// Route53IgnoreKeys are stripped for Route 53 parity comparison.
var Route53IgnoreKeys = []string{
	"Id",
	"CallerReference",
	"CreatedDate",
	"SubmittedAt",
	"Location",
	"DelegationSet",
	"NameServers",
	"ResourceRecordSetCount",
	"IsTruncated",
	"MaxItems",
	"Marker",
	"NextRecordName",
	"NextRecordType",
	"NextRecordIdentifier",
}

func sortRoute53ListArrays(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	sortRoute53ListInValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortRoute53ListInValue(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if info, ok := m["ChangeInfo"].(map[string]any); ok {
		delete(info, "Id")
		m["ChangeInfo"] = info
	}
	if list, ok := m["HostedZones"].([]any); ok {
		sort.Slice(list, func(i, j int) bool {
			ni, _ := list[i].(map[string]any)["Name"].(string)
			nj, _ := list[j].(map[string]any)["Name"].(string)
			return ni < nj
		})
		m["HostedZones"] = list
	}
	if list, ok := m["ResourceRecordSets"].([]any); ok {
		sort.Slice(list, func(i, j int) bool {
			li, _ := list[i].(map[string]any)
			lj, _ := list[j].(map[string]any)
			ni, _ := li["Name"].(string)
			nj, _ := lj["Name"].(string)
			if ni != nj {
				return ni < nj
			}
			ti, _ := li["Type"].(string)
			tj, _ := lj["Type"].(string)
			return ti < tj
		})
		m["ResourceRecordSets"] = list
	}
}

// NormalizeRoute53 prepares Route 53 SDK JSON for parity comparison.
func NormalizeRoute53(data []byte) ([]byte, error) {
	sorted, err := sortRoute53ListArrays(data)
	if err != nil {
		return nil, err
	}
	keys := append(append([]string{}, DefaultIgnoreKeys...), Route53IgnoreKeys...)
	stripped, err := StripKeys(sorted, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualRoute53 compares normalized Route 53 JSON blobs.
func EqualRoute53(a, b []byte) (bool, string) {
	ok, diff, _ := EqualRoute53WithDetail(a, b)
	return ok, diff
}

// EqualRoute53WithDetail compares normalized Route 53 JSON and returns the first field diff.
func EqualRoute53WithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeRoute53(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeRoute53(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
