package sns

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

const fifoNameSuffix = ".fifo"

// RequestError is an SNS sender fault with an AWS error code.
type RequestError struct {
	Code    string
	Message string
}

func (e *RequestError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func invalidParameter(message string) *RequestError {
	return &RequestError{Code: "InvalidParameter", Message: message}
}

// normalizeFIFOCreate applies AWS FIFO topic naming rules.
// A FIFO topic requires both a .fifo name and FifoTopic=true.
func normalizeFIFOCreate(name string, attrs map[string]string) (fifo, contentBased bool, err error) {
	fifoName := strings.HasSuffix(strings.TrimSpace(name), fifoNameSuffix)
	raw, hasFifo := attrs["FifoTopic"]
	fifoAttr := hasFifo && strings.EqualFold(strings.TrimSpace(raw), "true")
	if hasFifo && strings.TrimSpace(raw) != "" && !strings.EqualFold(raw, "true") && !strings.EqualFold(raw, "false") {
		return false, false, invalidParameter("Invalid parameter: Attributes.FifoTopic")
	}
	if fifoName != fifoAttr {
		return false, false, invalidParameter("Invalid parameter: Topic Name")
	}

	cbRaw, hasCB := attrs["ContentBasedDeduplication"]
	if hasCB && strings.TrimSpace(cbRaw) != "" && !strings.EqualFold(cbRaw, "true") && !strings.EqualFold(cbRaw, "false") {
		return false, false, invalidParameter("Invalid parameter: Attributes.ContentBasedDeduplication")
	}
	contentBased = strings.EqualFold(strings.TrimSpace(cbRaw), "true")
	if contentBased && !fifoAttr {
		return false, false, invalidParameter("ContentBasedDeduplication is only valid for FIFO topics")
	}
	return fifoAttr, contentBased, nil
}

func validatePublish(topic *state.StoredSNSTopic, values url.Values) (groupID, dedupID string, attrs map[string]string, err error) {
	if values == nil {
		values = url.Values{}
	}
	groupID = strings.TrimSpace(values.Get("MessageGroupId"))
	dedupID = strings.TrimSpace(values.Get("MessageDeduplicationId"))
	attrs = stringMessageAttributes(values)
	if topic == nil || !topic.Fifo {
		if groupID != "" {
			return "", "", nil, invalidParameter("MessageGroupId is only valid for FIFO topics")
		}
		if dedupID != "" {
			return "", "", nil, invalidParameter("MessageDeduplicationId is only valid for FIFO topics")
		}
		return "", "", attrs, nil
	}
	if groupID == "" {
		return "", "", nil, invalidParameter("Parameter MessageGroupId is required for FIFO topics")
	}
	if len(groupID) > 128 {
		return "", "", nil, invalidParameter("MessageGroupId must be shorter than or equal to 128 characters")
	}
	if dedupID == "" && topic.ContentBasedDeduplication {
		sum := sha256.Sum256([]byte(values.Get("Message")))
		dedupID = hex.EncodeToString(sum[:])
	}
	if dedupID == "" {
		return "", "", nil, invalidParameter("Parameter MessageDeduplicationId is required for FIFO topics")
	}
	if len(dedupID) > 128 {
		return "", "", nil, invalidParameter(fmt.Sprintf("MessageDeduplicationId must be shorter than or equal to 128 characters"))
	}
	return groupID, dedupID, attrs, nil
}
