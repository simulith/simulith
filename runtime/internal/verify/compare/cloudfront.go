package compare

// CloudFrontIgnoreKeys are stripped for CloudFront parity comparison.
var CloudFrontIgnoreKeys = []string{
	"Id",
	"ETag",
	"Location",
	"ARN",
	"DomainName",
	"Status",
	"LastModifiedTime",
	"InProgressInvalidationBatches",
	"ActiveTrustedSigners",
	"ActiveTrustedKeyGroups",
	"DistributionConfig",
}

// NormalizeCloudFront prepares CloudFront SDK JSON for parity comparison.
func NormalizeCloudFront(data []byte) ([]byte, error) {
	keys := append(append([]string{}, DefaultIgnoreKeys...), CloudFrontIgnoreKeys...)
	stripped, err := StripKeys(data, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualCloudFront compares normalized CloudFront JSON blobs.
func EqualCloudFront(a, b []byte) (bool, string) {
	ok, diff, _ := EqualCloudFrontWithDetail(a, b)
	return ok, diff
}

// EqualCloudFrontWithDetail compares normalized CloudFront JSON and returns the first field diff.
func EqualCloudFrontWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeCloudFront(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeCloudFront(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
