package sqs

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	defaultDelaySeconds              = "0"
	defaultMessageRetentionPeriod    = "345600"
	defaultMaximumMessageSize        = "262144"
	defaultReceiveMessageWaitSeconds = "0"
)

// supportedQueueAttributeNames is the MVP GetQueueAttributes subset.
var supportedQueueAttributeNames = []string{
	"QueueArn",
	"FifoQueue",
	"ContentBasedDeduplication",
	"VisibilityTimeout",
	"DelaySeconds",
	"ReceiveMessageWaitTimeSeconds",
	"MessageRetentionPeriod",
	"MaximumMessageSize",
	"RedrivePolicy",
	"ApproximateNumberOfMessages",
	"ApproximateNumberOfMessagesNotVisible",
	"ApproximateNumberOfMessagesDelayed",
	"CreatedTimestamp",
	"LastModifiedTimestamp",
	"Policy",
	"SqsManagedSseEnabled",
	"KmsMasterKeyId",
	"KmsDataKeyReusePeriodSeconds",
	"RedriveAllowPolicy",
	"DeduplicationScope",
	"FifoThroughputLimit",
}

// ParseGetQueueAttributeNames collects AttributeName.N from Query form values.
func ParseGetQueueAttributeNames(values map[string][]string) []string {
	return ParseAttributeNameList(values, "AttributeName.")
}

// BuildQueueArn returns the standard SQS queue ARN for local emulation.
func BuildQueueArn(region, accountID, queueName string) string {
	if accountID == "" {
		accountID = defaultAccountID
	}
	if region == "" {
		region = "us-east-1"
	}
	return fmt.Sprintf("arn:aws:sqs:%s:%s:%s", region, accountID, queueName)
}

// BuildQueueAttributes merges stored queue metadata, defaults, and message counts.
func BuildQueueAttributes(queue *state.StoredQueue, counts state.QueueMessageCounts, region, accountID string) map[string]string {
	attrs := defaultQueueAttributes()

	if queue != nil && len(queue.Attributes) > 0 {
		var stored map[string]string
		if err := json.Unmarshal(queue.Attributes, &stored); err == nil {
			for k, v := range stored {
				attrs[k] = v
			}
		}
	}

	name := ""
	if queue != nil {
		name = queue.Name
	}
	attrs["QueueArn"] = BuildQueueArn(region, accountID, name)

	createdTS := queueCreatedUnix("")
	if queue != nil {
		createdTS = queueCreatedUnix(queue.CreatedAt)
	}
	attrs["CreatedTimestamp"] = createdTS
	modTS := createdTS
	if queue != nil && strings.TrimSpace(queue.UpdatedAt) != "" {
		modTS = queueCreatedUnix(queue.UpdatedAt)
	}
	attrs["LastModifiedTimestamp"] = modTS

	attrs["ApproximateNumberOfMessages"] = strconv.Itoa(counts.Available)
	attrs["ApproximateNumberOfMessagesNotVisible"] = strconv.Itoa(counts.NotVisible)
	attrs["ApproximateNumberOfMessagesDelayed"] = strconv.Itoa(counts.Delayed)

	return attrs
}

func defaultQueueAttributes() map[string]string {
	return map[string]string{
		"VisibilityTimeout":             strconv.Itoa(defaultVisibilityTimeout),
		"DelaySeconds":                defaultDelaySeconds,
		"ReceiveMessageWaitTimeSeconds": defaultReceiveMessageWaitSeconds,
		"MessageRetentionPeriod":        defaultMessageRetentionPeriod,
		"MaximumMessageSize":            defaultMaximumMessageSize,
	}
}

var createNumericAttributeNames = map[string]struct{}{
	"VisibilityTimeout":             {},
	"DelaySeconds":                  {},
	"ReceiveMessageWaitTimeSeconds": {},
	"MessageRetentionPeriod":        {},
	"MaximumMessageSize":              {},
}

// AttributesMatchForCreate reports whether requested CreateQueue attributes match stored queue metadata.
// Only keys present in requested are compared; omitted keys do not affect the result (AWS parity).
func AttributesMatchForCreate(requested map[string]string, storedAttrsJSON []byte) (bool, error) {
	if len(requested) == 0 {
		return true, nil
	}
	stored := defaultQueueAttributes()
	if len(storedAttrsJSON) > 0 {
		var overlay map[string]string
		if err := json.Unmarshal(storedAttrsJSON, &overlay); err != nil {
			return false, fmt.Errorf("invalid stored queue attributes")
		}
		for k, v := range overlay {
			stored[k] = v
		}
	}
	for name, reqVal := range requested {
		storedVal := stored[name]
		reqNorm, err := normalizeCreateAttributeValue(name, reqVal)
		if err != nil {
			return false, err
		}
		storedNorm, err := normalizeCreateAttributeValue(name, storedVal)
		if err != nil {
			return false, err
		}
		if reqNorm != storedNorm {
			return false, nil
		}
	}
	return true, nil
}

func normalizeCreateAttributeValue(name, value string) (string, error) {
	value = strings.TrimSpace(value)
	if _, ok := createNumericAttributeNames[name]; ok {
		if value == "" {
			return "", nil
		}
		n, err := strconv.Atoi(value)
		if err != nil {
			return "", fmt.Errorf("%s must be an integer", name)
		}
		return strconv.Itoa(n), nil
	}
	return value, nil
}

// FilterQueueAttributes returns attributes requested by name (All = full MVP subset).
// Empty requestedNames returns the full MVP subset (Terraform-friendly; see runtime/docs/sqs.md).
func FilterQueueAttributes(full map[string]string, requestedNames []string) map[string]string {
	if len(requestedNames) == 0 {
		return pickSupported(full, supportedQueueAttributeNames)
	}
	for _, n := range requestedNames {
		if strings.EqualFold(strings.TrimSpace(n), "All") {
			return pickSupported(full, supportedQueueAttributeNames)
		}
	}
	out := make(map[string]string)
	for _, n := range requestedNames {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if v, ok := full[n]; ok {
			out[n] = v
		}
	}
	return out
}

func pickSupported(full map[string]string, names []string) map[string]string {
	out := make(map[string]string, len(names))
	for _, n := range names {
		if v, ok := full[n]; ok {
			out[n] = v
		}
	}
	return out
}

// SortedAttributeEntries returns map entries sorted by name for stable XML output.
func SortedAttributeEntries(attrs map[string]string) []queryresp.QueueAttributeEntry {
	names := make([]string, 0, len(attrs))
	for k := range attrs {
		names = append(names, k)
	}
	sort.Strings(names)
	out := make([]queryresp.QueueAttributeEntry, 0, len(names))
	for _, n := range names {
		out = append(out, queryresp.QueueAttributeEntry{Name: n, Value: attrs[n]})
	}
	return out
}

func queueCreatedUnix(createdAt string) string {
	if createdAt == "" {
		return "0"
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05Z",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, createdAt); err == nil {
			return strconv.FormatInt(t.Unix(), 10)
		}
	}
	return "0"
}
