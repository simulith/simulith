package sqs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	minMessageRetentionPeriod = 60
	maxMessageRetentionPeriod = 1209600
	minMaximumMessageSize     = 1024
	maxMaximumMessageSize     = 1048576
	maxReceiveMessageWait     = 20
)

var rejectedSetQueueAttributeNames = map[string]struct{}{
	"FifoQueue":                             {},
	"QueueArn":                              {},
	"ApproximateNumberOfMessages":           {},
	"ApproximateNumberOfMessagesNotVisible": {},
	"ApproximateNumberOfMessagesDelayed":    {},
	"CreatedTimestamp":                      {},
	"LastModifiedTimestamp":                 {},
}

// ValidateSetQueueAttributes normalizes and validates attributes for SetQueueAttributes.
func ValidateSetQueueAttributes(attrs map[string]string) (map[string]string, error) {
	if len(attrs) == 0 {
		return nil, fmt.Errorf("at least one attribute is required")
	}
	out := make(map[string]string, len(attrs))
	for name, value := range attrs {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, fmt.Errorf("attribute name is required")
		}
		if _, rejected := rejectedSetQueueAttributeNames[name]; rejected {
			return nil, fmt.Errorf("attribute %s is not supported", name)
		}
		normalized, err := validateSettableQueueAttribute(name, value)
		if err != nil {
			return nil, err
		}
		out[name] = normalized
	}
	return out, nil
}

func validateSettableQueueAttribute(name, value string) (string, error) {
	switch name {
	case "VisibilityTimeout":
		n, err := ParseVisibilityTimeout(strings.TrimSpace(value))
		if err != nil {
			return "", err
		}
		return strconv.Itoa(n), nil
	case "DelaySeconds":
		return validateIntRange(value, "DelaySeconds", 0, maxDelaySeconds)
	case "ReceiveMessageWaitTimeSeconds":
		return validateIntRange(value, "ReceiveMessageWaitTimeSeconds", 0, maxReceiveMessageWait)
	case "MessageRetentionPeriod":
		return validateIntRange(value, "MessageRetentionPeriod", minMessageRetentionPeriod, maxMessageRetentionPeriod)
	case "MaximumMessageSize":
		return validateIntRange(value, "MaximumMessageSize", minMaximumMessageSize, maxMaximumMessageSize)
	case "RedrivePolicy":
		return value, ValidateRedrivePolicy(value)
	case "Policy":
		return strings.TrimSpace(value), nil
	case "SqsManagedSseEnabled":
		val := strings.TrimSpace(value)
		if strings.EqualFold(val, "true") || strings.EqualFold(val, "false") {
			return strings.ToLower(val), nil
		}
		return val, nil
	case "KmsMasterKeyId":
		return strings.TrimSpace(value), nil
	case "KmsDataKeyReusePeriodSeconds":
		return validateIntRange(value, "KmsDataKeyReusePeriodSeconds", 60, 86400)
	case "RedriveAllowPolicy":
		return strings.TrimSpace(value), nil
	case "ContentBasedDeduplication":
		val := strings.TrimSpace(value)
		if strings.EqualFold(val, "true") || strings.EqualFold(val, "false") {
			return strings.ToLower(val), nil
		}
		return val, nil
	case "DeduplicationScope":
		val := strings.TrimSpace(value)
		if !strings.EqualFold(val, "queue") && !strings.EqualFold(val, "messageGroup") {
			return "", fmt.Errorf("InvalidAttributeValue: DeduplicationScope must be queue or messageGroup")
		}
		return val, nil
	case "FifoThroughputLimit":
		val := strings.TrimSpace(value)
		if !strings.EqualFold(val, "perQueue") && !strings.EqualFold(val, "perMessageGroupId") {
			return "", fmt.Errorf("InvalidAttributeValue: FifoThroughputLimit must be perQueue or perMessageGroupId")
		}
		return val, nil
	default:
		return "", fmt.Errorf("attribute %s is not supported", name)
	}
}

func validateIntRange(raw, name string, min, max int) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return "", fmt.Errorf("%s must be an integer", name)
	}
	if n < min || n > max {
		return "", fmt.Errorf("%s must be between %d and %d", name, min, max)
	}
	return strconv.Itoa(n), nil
}

// ValidateRedrivePolicy checks RedrivePolicy JSON shape.
func ValidateRedrivePolicy(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("RedrivePolicy is required")
	}
	var policy struct {
		DeadLetterTargetArn string          `json:"deadLetterTargetArn"`
		MaxReceiveCount     json.Number     `json:"maxReceiveCount"`
	}
	if err := json.Unmarshal([]byte(raw), &policy); err != nil {
		return fmt.Errorf("RedrivePolicy must be valid JSON")
	}
	if strings.TrimSpace(policy.DeadLetterTargetArn) == "" {
		return fmt.Errorf("RedrivePolicy deadLetterTargetArn is required")
	}
	if !strings.HasPrefix(policy.DeadLetterTargetArn, "arn:aws:sqs:") {
		return fmt.Errorf("RedrivePolicy deadLetterTargetArn must be an SQS queue ARN")
	}
	n, err := policy.MaxReceiveCount.Int64()
	if err != nil || n < 1 {
		return fmt.Errorf("RedrivePolicy maxReceiveCount must be at least 1")
	}
	return nil
}

func (h *Handler) setQueueAttributes(w http.ResponseWriter, _ *http.Request, op contracts.QueryOperation, values url.Values) {
	queueURL := values.Get("QueueUrl")
	queueName, err := ParseQueueNameFromURL(queueURL)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	attrs := ParseAttributes(values)
	normalized, err := ValidateSetQueueAttributes(attrs)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidAttributeValue", err.Error()))
		return
	}

	ctx := context.Background()
	if err := h.Store.UpdateQueueAttributes(ctx, queueName, normalized); err != nil {
		if errors.Is(err, state.ErrQueueNotFound) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(sqsFaultQueueDoesNotExist,
				"The specified queue does not exist."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to update queue attributes"))
		return
	}

	queryresp.WriteSetQueueAttributes(w)
}
