package compare

// LambdaIgnoreKeys are stripped for Lambda parity comparison (volatile or account-specific fields).
var LambdaIgnoreKeys = []string{
	"FunctionArn",
	"LastModified",
	"CodeSha256",
	"CodeSize",
	"Version",
	"RevisionId",
	"Location",
	"RepositoryType",
	"SigningProfileVersionArn",
	"SigningJobArn",
	"PackageType",
	"ResponseMetadata",
	"ResultMetadata",
	"UUID",
	"StateTransitionReason",
	"LastProcessingResult",
}

// LambdaESMIgnoreKeys are stripped when comparing event source mapping responses.
var LambdaESMIgnoreKeys = []string{
	"UUID",
	"LastModified",
	"EventSourceArn",
	"FunctionArn",
	"ResponseMetadata",
	"ResultMetadata",
}

// NormalizeLambda prepares Lambda configuration JSON for parity comparison.
func NormalizeLambda(data []byte) ([]byte, error) {
	keys := append(append([]string{}, DefaultIgnoreKeys...), LambdaIgnoreKeys...)
	stripped, err := StripKeys(data, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// NormalizeLambdaESM prepares ESM JSON for parity comparison.
func NormalizeLambdaESM(data []byte) ([]byte, error) {
	keys := append(append([]string{}, DefaultIgnoreKeys...), LambdaESMIgnoreKeys...)
	stripped, err := StripKeys(data, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// NormalizeLambdaInvokePayload canonicalizes invoke response JSON for comparison.
func NormalizeLambdaInvokePayload(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return []byte("{}"), nil
	}
	stripped, err := StripKeys(data, "ResponseMetadata", "ResultMetadata")
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualLambda compares normalized Lambda JSON blobs.
func EqualLambda(a, b []byte) (bool, string) {
	ok, diff, _ := EqualLambdaWithDetail(a, b)
	return ok, diff
}

// EqualLambdaWithDetail compares normalized Lambda JSON and returns the first field diff.
func EqualLambdaWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	return equalNormalized(a, b)
}
