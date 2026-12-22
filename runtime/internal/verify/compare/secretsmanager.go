package compare

import (
	"encoding/json"
	"sort"
)

// SecretsManagerIgnoreKeys are stripped for Secrets Manager parity comparison.
var SecretsManagerIgnoreKeys = []string{
	"ARN",
	"VersionId",
	"CreatedDate",
	"DeletedDate",
	"DeletionDate",
	"LastChangedDate",
	"LastAccessedDate",
	"NextRotationDate",
	"SecretVersionsToStages",
	"VersionStages",
	"OwningService",
	"PrimaryRegion",
	"ReplicationStatus",
	"Tags",
}

func sortSecretListArrays(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	sortSecretListInValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortSecretListInValue(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if list, ok := m["SecretList"].([]any); ok {
		sort.Slice(list, func(i, j int) bool {
			ni, _ := list[i].(map[string]any)["Name"].(string)
			nj, _ := list[j].(map[string]any)["Name"].(string)
			return ni < nj
		})
		m["SecretList"] = list
	}
}

// NormalizeSecretsManager prepares Secrets Manager SDK JSON for parity comparison.
func NormalizeSecretsManager(data []byte) ([]byte, error) {
	sorted, err := sortSecretListArrays(data)
	if err != nil {
		return nil, err
	}
	keys := append(append([]string{}, DefaultIgnoreKeys...), SecretsManagerIgnoreKeys...)
	stripped, err := StripKeys(sorted, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualSecretsManager compares normalized Secrets Manager JSON blobs.
func EqualSecretsManager(a, b []byte) (bool, string) {
	ok, diff, _ := EqualSecretsManagerWithDetail(a, b)
	return ok, diff
}

// EqualSecretsManagerWithDetail compares normalized Secrets Manager JSON and returns the first field diff.
func EqualSecretsManagerWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeSecretsManager(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeSecretsManager(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
