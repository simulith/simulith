package compare

import (
	"encoding/json"
	"regexp"
	"sort"
)

// KMSIgnoreKeys are stripped for KMS parity comparison.
var KMSIgnoreKeys = []string{
	"KeyId",
	"CurrentKeyMaterialId",
	"Arn",
	"AWSAccountId",
	"CreationDate",
	"NextRotationDate",
	"OnDemandRotationStartDate",
	"DeletionDate",
	"ValidTo",
	"CiphertextBlob",
	"EncryptionAlgorithm",
	"KeyManager",
	"CloudHsmClusterId",
	"ExpirationModel",
	"CustomKeyStoreId",
	"XksKeyConfiguration",
	"MultiRegionConfiguration",
	"PendingDeletionWindowInDays",
}

func sortKMSListArrays(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	sortKMSListInValue(v)
	canonicalizeKeyPolicy(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortKMSListInValue(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if list, ok := m["Aliases"].([]any); ok {
		sort.Slice(list, func(i, j int) bool {
			ni, _ := list[i].(map[string]any)["AliasName"].(string)
			nj, _ := list[j].(map[string]any)["AliasName"].(string)
			return ni < nj
		})
		m["Aliases"] = list
	}
}

var iamAccountARN = regexp.MustCompile(`arn:aws:iam::\d{12}:`)

// canonicalizeKeyPolicy parses a Policy document so whitespace, key order, and
// the caller account in IAM ARNs do not fail a compare. Simulith uses
// 000000000000; real AWS uses the caller account.
func canonicalizeKeyPolicy(v any) {
	switch t := v.(type) {
	case map[string]any:
		if policy, ok := t["Policy"].(string); ok {
			if canon, ok := canonicalPolicyJSON(policy); ok {
				t["Policy"] = canon
			}
		}
		for _, val := range t {
			canonicalizeKeyPolicy(val)
		}
	case []any:
		for _, val := range t {
			canonicalizeKeyPolicy(val)
		}
	}
}

func canonicalPolicyJSON(raw string) (string, bool) {
	var doc any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return "", false
	}
	rewriteIAMAccount(doc)
	out, err := json.Marshal(doc)
	if err != nil {
		return "", false
	}
	return string(out), true
}

func rewriteIAMAccount(v any) {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if s, ok := val.(string); ok {
				t[k] = iamAccountARN.ReplaceAllString(s, "arn:aws:iam::000000000000:")
			} else {
				rewriteIAMAccount(val)
			}
		}
	case []any:
		for i, val := range t {
			if s, ok := val.(string); ok {
				t[i] = iamAccountARN.ReplaceAllString(s, "arn:aws:iam::000000000000:")
			} else {
				rewriteIAMAccount(val)
			}
		}
	}
}

// NormalizeKMS prepares KMS SDK JSON for parity comparison.
func NormalizeKMS(data []byte) ([]byte, error) {
	sorted, err := sortKMSListArrays(data)
	if err != nil {
		return nil, err
	}
	keys := append(append([]string{}, DefaultIgnoreKeys...), KMSIgnoreKeys...)
	stripped, err := StripKeys(sorted, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualKMS compares normalized KMS JSON blobs.
func EqualKMS(a, b []byte) (bool, string) {
	ok, diff, _ := EqualKMSWithDetail(a, b)
	return ok, diff
}

// EqualKMSWithDetail compares normalized KMS JSON and returns the first field diff.
func EqualKMSWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeKMS(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeKMS(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
