package sqs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

// MissingParameterError is returned when a required SQS parameter is absent.
type MissingParameterError struct {
	Parameter string
}

func (e *MissingParameterError) Error() string {
	return fmt.Sprintf("The request must contain the parameter %s", e.Parameter)
}

const fifoNameSuffix = ".fifo"

// IsFIFOQueueName reports whether the queue name ends with .fifo.
func IsFIFOQueueName(name string) bool {
	return strings.HasSuffix(strings.TrimSpace(name), fifoNameSuffix)
}

// QueueIsFIFO reads FifoQueue=true from stored queue attributes.
func QueueIsFIFO(q *state.StoredQueue) bool {
	if q == nil {
		return false
	}
	if IsFIFOQueueName(q.Name) {
		return true
	}
	attrs := parseQueueAttrsMap(q.Attributes)
	return strings.EqualFold(strings.TrimSpace(attrs["FifoQueue"]), "true")
}

func parseQueueAttrsMap(attrsJSON []byte) map[string]string {
	out := map[string]string{}
	if len(attrsJSON) == 0 {
		return out
	}
	_ = json.Unmarshal(attrsJSON, &out)
	return out
}

// ContentBasedDeduplicationEnabled reads the queue attribute.
func ContentBasedDeduplicationEnabled(q *state.StoredQueue) bool {
	attrs := parseQueueAttrsMap(nil)
	if q != nil {
		attrs = parseQueueAttrsMap(q.Attributes)
	}
	return strings.EqualFold(strings.TrimSpace(attrs["ContentBasedDeduplication"]), "true")
}

// NormalizeCreateQueueAttributes applies AWS FIFO naming rules and sets FifoQueue when implied.
func NormalizeCreateQueueAttributes(name string, attrs map[string]string) (map[string]string, error) {
	if attrs == nil {
		attrs = map[string]string{}
	}
	fifoName := IsFIFOQueueName(name)
	raw, hasFifo := attrs["FifoQueue"]
	fifoAttr := hasFifo && strings.EqualFold(strings.TrimSpace(raw), "true")
	if hasFifo && strings.EqualFold(strings.TrimSpace(raw), "false") {
		fifoAttr = false
	}

	if fifoName && !hasFifo {
		attrs["FifoQueue"] = "true"
		fifoAttr = true
	}
	if fifoName != fifoAttr {
		return nil, fmt.Errorf("Queue name must end with the .fifo suffix and FifoQueue attribute must be set to true")
	}
	if fifoAttr && !fifoName {
		return nil, fmt.Errorf("Queue name must end with the .fifo suffix and FifoQueue attribute must be set to true")
	}
	if fifoAttr {
		if _, ok := attrs["ContentBasedDeduplication"]; !ok {
			attrs["ContentBasedDeduplication"] = "true"
		}
	}
	return attrs, nil
}

// ValidateCreateQueueAttributes validates attribute combinations on CreateQueue.
func ValidateCreateQueueAttributes(attrs map[string]string) error {
	if v, ok := attrs["FifoThroughputLimit"]; ok && strings.TrimSpace(v) != "" {
		trimmed := strings.TrimSpace(v)
		if !strings.EqualFold(trimmed, "perQueue") && !strings.EqualFold(trimmed, "perMessageGroupId") {
			return fmt.Errorf("InvalidAttributeValue: FifoThroughputLimit must be perQueue or perMessageGroupId")
		}
	}
	if v, ok := attrs["DeduplicationScope"]; ok && strings.TrimSpace(v) != "" {
		trimmed := strings.TrimSpace(v)
		if !strings.EqualFold(trimmed, "queue") && !strings.EqualFold(trimmed, "messageGroup") {
			return fmt.Errorf("InvalidAttributeValue: DeduplicationScope must be queue or messageGroup")
		}
	}
	return nil
}

// ValidateSendParamsForQueue validates SendMessage fields for standard vs FIFO queues.
func ValidateSendParamsForQueue(fifo, contentBasedDedup bool, values url.Values) (messageGroupID, deduplicationID string, err error) {
	groupID := strings.TrimSpace(values.Get("MessageGroupId"))
	dedupID := strings.TrimSpace(values.Get("MessageDeduplicationId"))

	if !fifo {
		if groupID != "" {
			return "", "", fmt.Errorf("MessageGroupId is not supported in this MVP release")
		}
		if dedupID != "" {
			return "", "", fmt.Errorf("MessageDeduplicationId is not supported in this MVP release")
		}
		return "", "", nil
	}

	if groupID == "" {
		return "", "", &MissingParameterError{Parameter: "MessageGroupId"}
	}
	if len(groupID) > 128 {
		return "", "", fmt.Errorf("MessageGroupId must be shorter than or equal to 128 characters")
	}

	if dedupID == "" && contentBasedDedup {
		body := values.Get("MessageBody")
		sum := sha256.Sum256([]byte(body))
		dedupID = hex.EncodeToString(sum[:])
	}
	if dedupID == "" {
		return "", "", &MissingParameterError{Parameter: "MessageDeduplicationId"}
	}
	if len(dedupID) > 128 {
		return "", "", fmt.Errorf("MessageDeduplicationId must be shorter than or equal to 128 characters")
	}
	return groupID, dedupID, nil
}

// ValidateFIFOPerMessageDelay rejects DelaySeconds on FIFO SendMessage (AWS queue-type rule).
func ValidateFIFOPerMessageDelay(fifo bool, delaySeconds int) error {
	if fifo && delaySeconds > 0 {
		return fmt.Errorf("Value %d for parameter DelaySeconds is invalid. Reason: The request includes a parameter that is not valid for this queue type", delaySeconds)
	}
	return nil
}

// ValidateSendBatchEntryForQueue validates one SendMessageBatch entry for the queue type.
func ValidateSendBatchEntryForQueue(fifo, contentBasedDedup bool, fields map[string]string) (messageGroupID, deduplicationID string, err error) {
	values := url.Values{}
	if v := fields["MessageGroupId"]; v != "" {
		values.Set("MessageGroupId", v)
	}
	if v := fields["MessageDeduplicationId"]; v != "" {
		values.Set("MessageDeduplicationId", v)
	}
	values.Set("MessageBody", fields["MessageBody"])
	return ValidateSendParamsForQueue(fifo, contentBasedDedup, values)
}
