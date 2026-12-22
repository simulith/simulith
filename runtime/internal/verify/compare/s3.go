package compare

// S3IgnoreKeys are stripped for S3 parity comparison (volatile or account-specific fields).
var S3IgnoreKeys = []string{
	"Owner",
	"BucketRegion",
	"RequestCharged",
	"ServerSideEncryption",
	"SSEKMSKeyId",
	"BucketKeyEnabled",
	"ChecksumAlgorithm",
	"ChecksumType",
	"ResponseMetadata",
	"ResultMetadata",
}

// NormalizeS3 prepares S3 SDK JSON for parity comparison.
func NormalizeS3(data []byte) ([]byte, error) {
	keys := append(append([]string{}, DefaultIgnoreKeys...), S3IgnoreKeys...)
	stripped, err := StripKeys(data, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualS3 compares normalized S3 JSON blobs.
func EqualS3(a, b []byte) (bool, string) {
	ok, diff, _ := EqualS3WithDetail(a, b)
	return ok, diff
}

// EqualS3WithDetail compares normalized S3 JSON and returns the first field diff.
func EqualS3WithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeS3(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeS3(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
