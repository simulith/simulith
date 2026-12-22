package compare

import (
	"encoding/json"
	"sort"
)

// ACMIgnoreKeys are stripped for ACM parity comparison.
var ACMIgnoreKeys = []string{
	"CertificateArn",
	"CreatedAt",
	"IssuedAt",
	"NotBefore",
	"NotAfter",
	"Status",
	"InUse",
	"InUseBy",
	"KeyAlgorithm",
	"SignatureAlgorithm",
	"RenewalEligibility",
	"RevokedAt",
	"RevocationReason",
	"ExtendedKeyUsages",
	"Options",
	"DomainValidationOptions",
	"FailureReason",
	"Serial",
	"ImportedAt",
}

func sortACMArrays(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	sortACMInValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortACMInValue(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if cert, ok := m["Certificate"].(map[string]any); ok {
		if sans, ok := cert["SubjectAlternativeNames"].([]any); ok {
			sort.Slice(sans, func(i, j int) bool {
				si, _ := sans[i].(string)
				sj, _ := sans[j].(string)
				return si < sj
			})
			cert["SubjectAlternativeNames"] = sans
		}
		m["Certificate"] = cert
	}
	if list, ok := m["CertificateSummaryList"].([]any); ok {
		sort.Slice(list, func(i, j int) bool {
			li, _ := list[i].(map[string]any)
			lj, _ := list[j].(map[string]any)
			ni, _ := li["DomainName"].(string)
			nj, _ := lj["DomainName"].(string)
			return ni < nj
		})
		m["CertificateSummaryList"] = list
	}
}

// NormalizeACM prepares ACM SDK JSON for parity comparison.
func NormalizeACM(data []byte) ([]byte, error) {
	sorted, err := sortACMArrays(data)
	if err != nil {
		return nil, err
	}
	keys := append(append([]string{}, DefaultIgnoreKeys...), ACMIgnoreKeys...)
	stripped, err := StripKeys(sorted, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualACM compares normalized ACM JSON blobs.
func EqualACM(a, b []byte) (bool, string) {
	ok, diff, _ := EqualACMWithDetail(a, b)
	return ok, diff
}

// EqualACMWithDetail compares normalized ACM JSON and returns the first field diff.
func EqualACMWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeACM(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeACM(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
