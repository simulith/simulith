package compare

// APIGatewayIgnoreKeys are stripped for API Gateway parity comparison.
var APIGatewayIgnoreKeys = []string{
	"id",
	"Id",
	"createdDate",
	"CreatedDate",
	"rootResourceId",
	"RootResourceId",
	"parentId",
	"ParentId",
	"deploymentId",
	"DeploymentId",
	"stageName",
	"StageName",
	"ResponseMetadata",
	"ResultMetadata",
}

// NormalizeAPIGateway prepares API Gateway SDK JSON for parity comparison.
func NormalizeAPIGateway(data []byte) ([]byte, error) {
	keys := append(append([]string{}, DefaultIgnoreKeys...), APIGatewayIgnoreKeys...)
	stripped, err := StripKeys(data, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualAPIGateway compares normalized API Gateway JSON blobs.
func EqualAPIGateway(a, b []byte) (bool, string) {
	ok, diff, _ := EqualAPIGatewayWithDetail(a, b)
	return ok, diff
}

// EqualAPIGatewayWithDetail compares normalized API Gateway JSON and returns the first field diff.
func EqualAPIGatewayWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeAPIGateway(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeAPIGateway(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
