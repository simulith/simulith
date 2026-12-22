package sns

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/services/sqs"
	"github.com/simulith/simulith/runtime/internal/state"
)

// AsyncLambdaInvoker runs a Lambda function asynchronously (Event-style).
type AsyncLambdaInvoker interface {
	InvokeAsync(ctx context.Context, functionName string, event []byte)
}

// SQSMessageWriter enqueues fan-out messages.
type SQSMessageWriter interface {
	PutMessage(ctx context.Context, msg state.StoredMessage) error
	GetQueue(ctx context.Context, name string) (*state.StoredQueue, error)
}

func (h *Handler) dispatchPublish(ctx context.Context, topicARN, messageID, subject, message, publishedAt string, attrs map[string]string) {
	subs, err := h.Store.ListSubscriptionsByTopicARN(ctx, topicARN)
	if err != nil || len(subs) == 0 {
		return
	}
	for _, sub := range subs {
		if !filterAllows(sub.FilterPolicy, attrs) {
			continue
		}
		switch strings.ToLower(sub.Protocol) {
		case "lambda":
			h.dispatchLambda(ctx, sub.Endpoint, topicARN, messageID, subject, message, publishedAt)
		case "sqs":
			h.dispatchSQS(ctx, sub.Endpoint, topicARN, messageID, subject, message, publishedAt)
		}
	}
}

func (h *Handler) dispatchLambda(ctx context.Context, endpoint, topicARN, messageID, subject, message, publishedAt string) {
	if h.Lambda == nil {
		return
	}
	event := buildLambdaSNSEvent(topicARN, messageID, subject, message, publishedAt)
	h.Lambda.InvokeAsync(ctx, endpoint, event)
}

func (h *Handler) dispatchSQS(ctx context.Context, queueARN, topicARN, messageID, subject, message, publishedAt string) {
	if h.SQS == nil {
		return
	}
	queueName, ok := parseSQSQueueNameFromARN(queueARN)
	if !ok {
		return
	}
	q, err := h.SQS.GetQueue(ctx, queueName)
	if err != nil || q.IsDeleting() {
		return
	}
	body, err := json.Marshal(map[string]string{
		"Type":      "Notification",
		"MessageId": messageID,
		"TopicArn":  topicARN,
		"Subject":   subject,
		"Message":   message,
		"Timestamp": publishedAt,
	})
	if err != nil {
		return
	}
	bodyStr := string(body)
	msgID, err := sqs.NewMessageID()
	if err != nil {
		return
	}
	_ = h.SQS.PutMessage(ctx, state.StoredMessage{
		MessageID:    msgID,
		QueueName:    queueName,
		Body:         bodyStr,
		MD5Body:      sqs.MD5OfBody(bodyStr),
		VisibleAfter: time.Now().UTC().Format(time.RFC3339),
	})
}

func buildLambdaSNSEvent(topicARN, messageID, subject, message, publishedAt string) []byte {
	type snsMsg struct {
		Type      string `json:"Type"`
		MessageId string `json:"MessageId"`
		TopicArn  string `json:"TopicArn"`
		Subject   string `json:"Subject,omitempty"`
		Message   string `json:"Message"`
		Timestamp string `json:"Timestamp"`
	}
	type record struct {
		EventSource  string `json:"EventSource"`
		EventVersion string `json:"EventVersion"`
		Sns          snsMsg `json:"Sns"`
	}
	payload := struct {
		Records []record `json:"Records"`
	}{
		Records: []record{{
			EventSource:  "aws:sns",
			EventVersion: "1.0",
			Sns: snsMsg{
				Type:      "Notification",
				MessageId: messageID,
				TopicArn:  topicARN,
				Subject:   subject,
				Message:   message,
				Timestamp: publishedAt,
			},
		}},
	}
	b, _ := json.Marshal(payload)
	return b
}

func parseSQSQueueNameFromARN(arn string) (string, bool) {
	const prefix = "arn:aws:sqs:"
	if !strings.HasPrefix(arn, prefix) {
		return "", false
	}
	parts := strings.SplitN(arn, ":", 6)
	if len(parts) < 6 || parts[5] == "" {
		return "", false
	}
	return parts[5], true
}

func subscriptionARN(topicARN, subID string) string {
	return topicARN + ":" + subID
}

func newSubscriptionID() string {
	return newMessageID()[:8]
}
