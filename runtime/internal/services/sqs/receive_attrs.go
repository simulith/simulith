package sqs

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

func buildReceivedPayloads(msgs []state.StoredMessage, sysNames, msgNames []string) []queryresp.ReceivedMessagePayload {
	out := make([]queryresp.ReceivedMessagePayload, 0, len(msgs))
	for _, msg := range msgs {
		payload := queryresp.ReceivedMessagePayload{
			MessageID:     msg.MessageID,
			ReceiptHandle: msg.ReceiptHandle,
			MD5OfBody:     msg.MD5Body,
			Body:          msg.Body,
		}

		if len(sysNames) > 0 {
			payload.SystemAttrs = buildSystemAttributes(msg, sysNames)
		}
		if len(msgNames) > 0 && len(msg.Attributes) > 0 {
			payload.MsgAttrs = filterMessageAttributes(msg.Attributes, msgNames)
		}
		out = append(out, payload)
	}
	return out
}

func buildSystemAttributes(msg state.StoredMessage, requested []string) []queryresp.NamedValue {
	var attrs []queryresp.NamedValue
	if WantsSystemAttribute(requested, "ApproximateReceiveCount") {
		attrs = append(attrs, queryresp.NamedValue{
			Name:  "ApproximateReceiveCount",
			Value: strconv.Itoa(msg.ReceiveCount),
		})
	}
	if WantsSystemAttribute(requested, "SentTimestamp") {
		if ms := epochMillisFromStored(msg.CreatedAt); ms != "" {
			attrs = append(attrs, queryresp.NamedValue{Name: "SentTimestamp", Value: ms})
		}
	}
	if WantsSystemAttribute(requested, "ApproximateFirstReceiveTimestamp") {
		if ms := epochMillisFromStored(msg.FirstReceivedAt); ms != "" {
			attrs = append(attrs, queryresp.NamedValue{Name: "ApproximateFirstReceiveTimestamp", Value: ms})
		}
	}
	if WantsSystemAttribute(requested, "SenderId") {
		attrs = append(attrs, queryresp.NamedValue{Name: "SenderId", Value: defaultEmulatorSenderID})
	}
	if WantsSystemAttribute(requested, "MessageGroupId") && msg.MessageGroupID != "" {
		attrs = append(attrs, queryresp.NamedValue{Name: "MessageGroupId", Value: msg.MessageGroupID})
	}
	if WantsSystemAttribute(requested, "MessageDeduplicationId") && msg.DeduplicationID != "" {
		attrs = append(attrs, queryresp.NamedValue{Name: "MessageDeduplicationId", Value: msg.DeduplicationID})
	}
	if WantsSystemAttribute(requested, "SequenceNumber") && msg.SequenceNumber != "" {
		attrs = append(attrs, queryresp.NamedValue{Name: "SequenceNumber", Value: msg.SequenceNumber})
	}
	return attrs
}

func filterMessageAttributes(attrsJSON []byte, requested []string) []queryresp.MessageAttributePayload {
	var stored map[string]map[string]string
	if err := json.Unmarshal(attrsJSON, &stored); err != nil {
		return nil
	}
	var out []queryresp.MessageAttributePayload
	for name, entry := range stored {
		if !WantsMessageAttribute(requested, name) {
			continue
		}
		typ := entry["Type"]
		if typ == "" {
			typ = "String"
		}
		out = append(out, queryresp.MessageAttributePayload{
			Name:        name,
			Value:       entry["Value"],
			DataType:    typ,
		})
	}
	return out
}

func epochMillisFromStored(ts string) string {
	ts = strings.TrimSpace(ts)
	if ts == "" {
		return ""
	}
	layouts := []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05Z07:00"}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, ts); err == nil {
			return strconv.FormatInt(t.UTC().UnixMilli(), 10)
		}
	}
	return ""
}
