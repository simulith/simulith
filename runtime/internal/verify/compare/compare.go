package compare

import (
	"encoding/json"
	"fmt"
	"sort"
)

// DefaultIgnoreKeys are JSON object keys stripped at any depth before comparison.
var DefaultIgnoreKeys = []string{
	"TableArn",
	"TableId",
	"CreationDateTime",
	"LatestStreamArn",
	"LastUpdateToPayPerRequestDateTime",
	"LastDecreaseDateTime",
	"LastIncreaseDateTime",
	"ConsumedCapacity",
	"ItemCollectionMetrics",
	"ResponseMetadata",
	"ResultMetadata",
	"RevisionId",
	"TableStatus",
	"BillingModeSummary",
	"ProvisionedThroughput",
	"ItemCount",
	"TableSizeBytes",
	"DeletionProtectionEnabled",
	"IndexStatus",
	"IndexArn",
	"IndexSizeBytes",
	"ArchivalSummary",
	"GlobalTableSettingsReplicationMode",
	"GlobalTableVersion",
	"GlobalTableWitnesses",
	"LatestStreamLabel",
	"OnDemandThroughput",
	"Replicas",
	"RestoreSummary",
	"SSEDescription",
	"TableClassSummary",
	"WarmThroughput",
	"MultiRegionConsistency",
}

// StripKeys removes named keys from a JSON object tree and returns canonical JSON.
func StripKeys(data []byte, keys ...string) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	ignore := map[string]struct{}{}
	for _, k := range keys {
		ignore[k] = struct{}{}
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, fmt.Errorf("unmarshal: %w", err)
	}
	stripped := stripValue(v, ignore)
	if stripped == nil {
		return []byte("null"), nil
	}
	out, err := json.Marshal(stripped)
	if err != nil {
		return nil, fmt.Errorf("marshal: %w", err)
	}
	return out, nil
}

func stripValue(v any, ignore map[string]struct{}) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			if _, skip := ignore[k]; skip {
				continue
			}
			out[k] = stripValue(val, ignore)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = stripValue(val, ignore)
		}
		return out
	default:
		return v
	}
}

// SortItemSets finds Items arrays in DynamoDB responses and sorts them for stable comparison.
func SortItemSets(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	sortItemsInValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortItemsInValue(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if items, ok := m["Items"].([]any); ok {
		sort.Slice(items, func(i, j int) bool {
			return canonicalJSON(items[i]) < canonicalJSON(items[j])
		})
		m["Items"] = items
	}
}

func canonicalJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// Normalize prepares SDK output JSON for parity comparison.
func Normalize(data []byte, extraIgnore ...string) ([]byte, error) {
	keys := append(append([]string{}, DefaultIgnoreKeys...), extraIgnore...)
	withSorted, err := SortItemSets(data)
	if err != nil {
		return nil, err
	}
	stripped, err := StripKeys(withSorted, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

func pruneNulls(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	pruned := pruneValue(v)
	if pruned == nil {
		return []byte("null"), nil
	}
	return json.Marshal(pruned)
}

func pruneValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			p := pruneValue(val)
			if p == nil {
				continue
			}
			out[k] = p
		}
		if len(out) == 0 {
			return nil
		}
		return out
	case []any:
		out := make([]any, 0, len(t))
		for _, val := range t {
			p := pruneValue(val)
			if p == nil {
				continue
			}
			out = append(out, p)
		}
		return out
	default:
		return v
	}
}

// Equal compares normalized JSON blobs.
func Equal(a, b []byte) (bool, string) {
	ok, diff, _ := EqualWithDetail(a, b)
	return ok, diff
}

// MarshalOutput JSON-encodes an SDK response value.
func MarshalOutput(v any) ([]byte, error) {
	if v == nil {
		return []byte("null"), nil
	}
	return json.Marshal(v)
}
