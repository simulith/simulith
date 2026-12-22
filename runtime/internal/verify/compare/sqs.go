package compare

import (
	"encoding/json"
	"net/url"
	"sort"
	"strings"
)

// SQSIgnoreKeys are stripped for SQS parity comparison (volatile or endpoint-specific fields).
var SQSIgnoreKeys = []string{
	"MessageId",
	"MD5OfMessageBody",
	"MD5OfMessageAttributes",
	"MD5OfMessageSystemAttributes",
	"ReceiptHandle",
	"SequenceNumber",
	"QueueArn",
	"ApproximateNumberOfMessages",
	"ApproximateNumberOfMessagesNotVisible",
	"ApproximateNumberOfMessagesDelayed",
}

// SortMessagesArrays sorts Messages slices in SQS responses by Body for stable comparison.
func SortMessagesArrays(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	sortMessagesInValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sortMessagesInValue(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if msgs, ok := m["Messages"].([]any); ok {
		sort.Slice(msgs, func(i, j int) bool {
			bi, _ := msgs[i].(map[string]any)["Body"].(string)
			bj, _ := msgs[j].(map[string]any)["Body"].(string)
			return bi < bj
		})
		m["Messages"] = msgs
	}
}

// NormalizeSQS prepares SQS SDK JSON for parity comparison.
func NormalizeSQS(data []byte) ([]byte, error) {
	sorted, err := SortMessagesArrays(data)
	if err != nil {
		return nil, err
	}
	withURLs, err := normalizeQueueURLs(sorted)
	if err != nil {
		return nil, err
	}
	keys := append(append([]string{}, DefaultIgnoreKeys...), SQSIgnoreKeys...)
	stripped, err := StripKeys(withURLs, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualSQS compares normalized SQS JSON blobs.
func EqualSQS(a, b []byte) (bool, string) {
	ok, diff, _ := EqualSQSWithDetail(a, b)
	return ok, diff
}

// EqualSQSWithDetail compares normalized SQS JSON and returns the first field diff.
func EqualSQSWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeSQS(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeSQS(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}

func normalizeQueueURLs(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	normalizeQueueURLInValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func normalizeQueueURLInValue(v any) {
	switch t := v.(type) {
	case map[string]any:
		if url, ok := t["QueueUrl"].(string); ok {
			t["QueueUrl"] = canonicalQueueURLPath(url)
		}
		for _, val := range t {
			normalizeQueueURLInValue(val)
		}
	case []any:
		for _, val := range t {
			normalizeQueueURLInValue(val)
		}
	}
}

func canonicalQueueURLPath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return raw
	}
	name := queueNameFromURL(raw)
	if name == "" {
		return raw
	}
	// Real AWS URLs use the caller account; Simulith uses 000000000000 — compare by queue name.
	return "/000000000000/" + name
}

func queueNameFromURL(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Path != "" {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) > 0 {
			return parts[len(parts)-1]
		}
	}
	parts := strings.Split(strings.Trim(raw, "/"), "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return ""
}
