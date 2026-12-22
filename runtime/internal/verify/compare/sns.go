package compare

// SNSIgnoreKeys are stripped for SNS parity comparison.
var SNSIgnoreKeys = []string{
	"MessageId",
	"SubscriptionArn",
}

// NormalizeSNS prepares SNS SDK JSON for parity comparison.
func NormalizeSNS(data []byte) ([]byte, error) {
	keys := append(append([]string{}, DefaultIgnoreKeys...), SNSIgnoreKeys...)
	stripped, err := StripKeys(data, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualSNS compares normalized SNS JSON blobs.
func EqualSNS(a, b []byte) (bool, string) {
	ok, diff, _ := EqualSNSWithDetail(a, b)
	return ok, diff
}

// EqualSNSWithDetail compares normalized SNS JSON and returns the first field diff.
func EqualSNSWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeSNS(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeSNS(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
