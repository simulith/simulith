package sqs

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	maxMessageBodyBytes = 1_048_576
	maxDelaySeconds     = 900
)

// ParseQueueNameFromURL extracts the queue name from a Simulith/AWS-style QueueUrl.
func ParseQueueNameFromURL(queueURL string) (string, error) {
	queueURL = strings.TrimSpace(queueURL)
	if queueURL == "" {
		return "", fmt.Errorf("QueueUrl is required")
	}
	u, err := url.Parse(queueURL)
	if err != nil {
		return "", fmt.Errorf("invalid QueueUrl")
	}
	path := strings.Trim(u.Path, "/")
	if path == "" {
		return "", fmt.Errorf("invalid QueueUrl")
	}
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		return "", fmt.Errorf("invalid QueueUrl")
	}
	name := parts[len(parts)-1]
	if name == "" {
		return "", fmt.Errorf("invalid QueueUrl")
	}
	return name, nil
}

// ValidateMessageBody checks SendMessage body rules for MVP.
func ValidateMessageBody(body string) error {
	if body == "" {
		return fmt.Errorf("MessageBody is required")
	}
	if len(body) > maxMessageBodyBytes {
		return fmt.Errorf("MessageBody must be shorter than or equal to 1048576 bytes")
	}
	return nil
}

// ParseDelaySeconds parses optional DelaySeconds from form values.
func ParseDelaySeconds(values url.Values) (int, error) {
	raw := strings.TrimSpace(values.Get("DelaySeconds"))
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("DelaySeconds must be an integer")
	}
	if n < 0 || n > maxDelaySeconds {
		return 0, fmt.Errorf("DelaySeconds must be between 0 and 900")
	}
	return n, nil
}

// RejectUnsupportedSendParams rejects FIFO-only SendMessage fields on standard queues.
// Prefer ValidateSendParamsForQueue when the queue type is known.
func RejectUnsupportedSendParams(values url.Values) error {
	_, _, err := ValidateSendParamsForQueue(false, false, values)
	return err
}

// ParseMessageAttributes extracts MessageAttribute.N.Name/Value/Type from Query form values.
func ParseMessageAttributes(values url.Values) map[string]map[string]string {
	type partial struct {
		name  string
		value string
		typ   string
	}
	byIndex := make(map[string]*partial)
	for key := range values {
		if !strings.HasPrefix(key, "MessageAttribute.") {
			continue
		}
		parts := strings.Split(key, ".")
		if len(parts) < 3 {
			continue
		}
		idx := parts[1]
		field := parts[len(parts)-1]
		p, ok := byIndex[idx]
		if !ok {
			p = &partial{}
			byIndex[idx] = p
		}
		switch field {
		case "Name":
			if len(parts) == 3 {
				p.name = values.Get(key)
			}
		case "Type":
			if len(parts) == 3 {
				p.typ = values.Get(key)
			}
		case "Value":
			if len(parts) == 3 {
				p.value = values.Get(key)
			}
		case "StringValue", "BinaryValue":
			p.value = values.Get(key)
		case "DataType":
			p.typ = values.Get(key)
		}
	}
	out := make(map[string]map[string]string)
	for _, p := range byIndex {
		if p.name == "" {
			continue
		}
		entry := map[string]string{"Value": p.value}
		if p.typ != "" {
			entry["Type"] = p.typ
		}
		out[p.name] = entry
	}
	return out
}

// MessageAttributesJSON marshals message attributes for storage.
func MessageAttributesJSON(attrs map[string]map[string]string) ([]byte, error) {
	if len(attrs) == 0 {
		return nil, nil
	}
	return json.Marshal(attrs)
}

// NewMessageID returns a random UUID v4 string.
func NewMessageID() (string, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return "", err
	}
	return id.String(), nil
}

// MD5OfBody returns the lowercase hex MD5 digest of the message body.
func MD5OfBody(body string) string {
	sum := md5.Sum([]byte(body))
	return hex.EncodeToString(sum[:])
}

// VisibleAfterUTC returns an RFC3339 timestamp when the message becomes visible.
func VisibleAfterUTC(delaySeconds int) string {
	return time.Now().UTC().Add(time.Duration(delaySeconds) * time.Second).Format(time.RFC3339)
}
