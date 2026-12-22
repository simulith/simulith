package sqs

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const (
	defaultAccountID = "000000000000"
	maxQueueNameLen  = 80
)

var (
	queueNamePattern     = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)
	fifoQueueNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,75}\.fifo$`)
)

// ValidateQueueName checks SQS queue naming rules for standard and FIFO queues.
func ValidateQueueName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("QueueName is required")
	}
	if len(name) > maxQueueNameLen {
		return fmt.Errorf("QueueName must be between 1 and %d characters", maxQueueNameLen)
	}
	if IsFIFOQueueName(name) {
		if !fifoQueueNamePattern.MatchString(name) {
			return fmt.Errorf("QueueName must be alphanumeric, hyphen, or underscore, and end with .fifo")
		}
		return nil
	}
	if !queueNamePattern.MatchString(name) {
		return fmt.Errorf("QueueName must be alphanumeric, hyphen, or underscore")
	}
	return nil
}

// BuildQueueURL constructs a local queue URL from request host and queue name.
func BuildQueueURL(r *http.Request, accountID, queueName string) string {
	if accountID == "" {
		accountID = defaultAccountID
	}
	base := requestBaseURL(r)
	return strings.TrimRight(base, "/") + "/" + accountID + "/" + queueName
}

func requestBaseURL(r *http.Request) string {
	if r == nil {
		return "http://127.0.0.1:4566"
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if fwd := r.Header.Get("X-Forwarded-Proto"); fwd != "" {
		scheme = strings.TrimSpace(strings.Split(fwd, ",")[0])
	}
	host := r.Host
	if host == "" {
		host = "127.0.0.1:4566"
	}
	return scheme + "://" + host
}

// ParseAttributes extracts Attribute.N.Name/Value pairs from Query form values.
func ParseAttributes(values url.Values) map[string]string {
	attrs := make(map[string]string)
	for key := range values {
		if !strings.HasPrefix(key, "Attribute.") {
			continue
		}
		parts := strings.Split(key, ".")
		if len(parts) < 3 {
			continue
		}
		field := parts[len(parts)-1]
		if field != "Name" && field != "Value" {
			continue
		}
		prefix := strings.Join(parts[:len(parts)-1], ".") + "."
		if field == "Name" {
			name := values.Get(key)
			valKey := prefix + "Value"
			if v := values.Get(valKey); name != "" {
				attrs[name] = v
			}
		}
	}
	return attrs
}

// AttributesJSON marshals attributes map for storage.
func AttributesJSON(attrs map[string]string) ([]byte, error) {
	if len(attrs) == 0 {
		return nil, nil
	}
	return json.Marshal(attrs)
}

// RejectUnsupportedAttributes validates CreateQueue attributes (FIFO supported).
func RejectUnsupportedAttributes(attrs map[string]string) error {
	return ValidateCreateQueueAttributes(attrs)
}
