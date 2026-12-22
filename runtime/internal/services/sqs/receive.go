package sqs

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	defaultVisibilityTimeout = 30
	maxVisibilityTimeout     = 43200
	maxWaitTimeSeconds       = 20
	defaultEmulatorSenderID  = "000000000000"
)

// ParseReceiptHandle extracts message id and receive count from a Simulith receipt handle.
func ParseReceiptHandle(handle string) (messageID string, receiveCount int, ok bool) {
	if !strings.HasPrefix(handle, "simulith:") {
		return "", 0, false
	}
	parts := strings.Split(handle, ":")
	if len(parts) < 4 {
		return "", 0, false
	}
	messageID = parts[1]
	n, err := strconv.Atoi(parts[2])
	if err != nil {
		return "", 0, false
	}
	return messageID, n, true
}

// ParseMaxNumberOfMessages parses MaxNumberOfMessages (1-10, default 1).
func ParseMaxNumberOfMessages(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 1, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("MaxNumberOfMessages must be an integer")
	}
	if n < 1 || n > 10 {
		return 0, fmt.Errorf("MaxNumberOfMessages must be between 1 and 10")
	}
	return n, nil
}

// ParseWaitTimeSeconds parses WaitTimeSeconds (0-20, default 0).
func ParseWaitTimeSeconds(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("WaitTimeSeconds must be an integer")
	}
	if n < 0 || n > maxWaitTimeSeconds {
		return 0, fmt.Errorf("WaitTimeSeconds must be between 0 and %d", maxWaitTimeSeconds)
	}
	return n, nil
}

// QueueReceiveMessageWaitSeconds returns the queue default long-poll wait (0-20).
func QueueReceiveMessageWaitSeconds(queue *state.StoredQueue) int {
	if queue == nil || len(queue.Attributes) == 0 {
		return 0
	}
	var stored map[string]string
	if err := json.Unmarshal(queue.Attributes, &stored); err != nil {
		return 0
	}
	raw := strings.TrimSpace(stored["ReceiveMessageWaitTimeSeconds"])
	if raw == "" {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0
	}
	if n > maxWaitTimeSeconds {
		return maxWaitTimeSeconds
	}
	return n
}

// ResolveEffectiveWaitSeconds applies AWS wait resolution: explicit request wins;
// omitted request uses queue ReceiveMessageWaitTimeSeconds; explicit 0 is short poll.
func ResolveEffectiveWaitSeconds(values map[string][]string, queue *state.StoredQueue) (int, error) {
	if _, ok := values["WaitTimeSeconds"]; ok {
		return ParseWaitTimeSeconds(firstValue(values, "WaitTimeSeconds"))
	}
	return QueueReceiveMessageWaitSeconds(queue), nil
}

func firstValue(values map[string][]string, key string) string {
	if vals, ok := values[key]; ok && len(vals) > 0 {
		return vals[0]
	}
	return ""
}

// ParseVisibilityTimeout parses VisibilityTimeout (0-43200, default 30).
func ParseVisibilityTimeout(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultVisibilityTimeout, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("VisibilityTimeout must be an integer")
	}
	if n < 0 || n > maxVisibilityTimeout {
		return 0, fmt.Errorf("VisibilityTimeout must be between 0 and 43200")
	}
	return n, nil
}

// ParseAttributeNameList collects AttributeName.N / MessageSystemAttributeName.N values.
func ParseAttributeNameList(values map[string][]string, keyPrefix string) []string {
	var names []string
	for key, vals := range values {
		if !strings.HasPrefix(key, keyPrefix) {
			continue
		}
		for _, v := range vals {
			v = strings.TrimSpace(v)
			if v != "" {
				names = append(names, v)
			}
		}
	}
	return names
}

// WantsAllAttributes reports whether All or .* was requested.
func WantsAllAttributes(names []string) bool {
	for _, n := range names {
		switch strings.TrimSpace(n) {
		case "All", ".*":
			return true
		}
	}
	return false
}

// WantsSystemAttribute reports whether a system attribute should be included.
func WantsSystemAttribute(requested []string, name string) bool {
	if WantsAllAttributes(requested) {
		return true
	}
	for _, n := range requested {
		if n == name {
			return true
		}
	}
	return false
}

// WantsMessageAttribute reports whether a message attribute should be included.
func WantsMessageAttribute(requested []string, name string) bool {
	if WantsAllAttributes(requested) {
		return true
	}
	for _, n := range requested {
		if n == name {
			return true
		}
		if strings.HasSuffix(n, ".*") {
			prefix := strings.TrimSuffix(n, ".*")
			if strings.HasPrefix(name, prefix) {
				return true
			}
		}
	}
	return false
}

// CollectSystemAttributeNames merges AttributeNames and MessageSystemAttributeNames.
func CollectSystemAttributeNames(values map[string][]string) []string {
	names := ParseAttributeNameList(values, "AttributeName.")
	sys := ParseAttributeNameList(values, "MessageSystemAttributeName.")
	return append(names, sys...)
}

// CollectMessageAttributeNames returns requested message attribute names.
func CollectMessageAttributeNames(values map[string][]string) []string {
	return ParseAttributeNameList(values, "MessageAttributeName.")
}
