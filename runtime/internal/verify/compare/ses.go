package compare

// SESIgnoreKeys are stripped for SES parity comparison.
var SESIgnoreKeys = []string{
	"MessageId",
	"RequestId",
	"VerificationToken",
	"VerificationStatus",
	"DkimEnabled",
	"DkimVerificationStatus",
	"DkimTokens",
}

// NormalizeSES prepares SES SDK JSON for parity comparison.
func NormalizeSES(data []byte) ([]byte, error) {
	keys := append(append([]string{}, DefaultIgnoreKeys...), SESIgnoreKeys...)
	stripped, err := StripKeys(data, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualSES compares normalized SES JSON blobs.
func EqualSES(a, b []byte) (bool, string) {
	ok, diff, _ := EqualSESWithDetail(a, b)
	return ok, diff
}

// EqualSESWithDetail compares normalized SES JSON and returns the first field diff.
func EqualSESWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeSES(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeSES(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
