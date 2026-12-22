package compare

// EventBridgeIgnoreKeys are stripped for EventBridge parity comparison.
var EventBridgeIgnoreKeys = []string{
	"RuleArn",
	"Arn",
	"EventBusName",
	"CreatedBy",
	"ManagedBy",
	"RoleArn",
	"CreationTime",
	"LastModifiedTime",
}

// NormalizeEventBridge prepares EventBridge SDK JSON for parity comparison.
func NormalizeEventBridge(data []byte) ([]byte, error) {
	keys := append(append([]string{}, DefaultIgnoreKeys...), EventBridgeIgnoreKeys...)
	stripped, err := StripKeys(data, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualEventBridge compares normalized EventBridge JSON blobs.
func EqualEventBridge(a, b []byte) (bool, string) {
	ok, diff, _ := EqualEventBridgeWithDetail(a, b)
	return ok, diff
}

// EqualEventBridgeWithDetail compares normalized EventBridge JSON and returns the first field diff.
func EqualEventBridgeWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeEventBridge(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeEventBridge(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
