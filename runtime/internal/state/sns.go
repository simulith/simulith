package state

import "context"

// StoredSNSTopic is a persisted SNS topic.
type StoredSNSTopic struct {
	TopicARN                  string
	TopicName                 string
	CreatedAt                 string
	Fifo                      bool
	ContentBasedDeduplication bool
	DisplayName               string
}

// StoredSNSMessage is a message published to a topic (local delivery log).
type StoredSNSMessage struct {
	TopicARN    string
	MessageID   string
	Subject     string
	Body        string
	PublishedAt string
}

// StoredSNSSubscription is a topic subscription (Lambda or SQS endpoint).
type StoredSNSSubscription struct {
	SubscriptionARN string
	TopicARN        string
	Protocol        string
	Endpoint        string
	Owner           string
	CreatedAt       string
	FilterPolicy    string
}

// SNSStore persists SNS topics and published messages.
type SNSStore interface {
	CreateTopic(ctx context.Context, topicName, topicARN, createdAt string) error
	UpdateTopicFIFO(ctx context.Context, topicARN string, fifo, contentBasedDedup bool) error
	UpdateTopicDisplayName(ctx context.Context, topicARN, displayName string) error
	GetTopicByARN(ctx context.Context, topicARN string) (*StoredSNSTopic, error)
	ListTopics(ctx context.Context) ([]StoredSNSTopic, error)
	DeleteTopic(ctx context.Context, topicARN string) error
	PublishMessage(ctx context.Context, topicARN, messageID, subject, body, publishedAt string) error
	PublishTrackedMessage(ctx context.Context, topicARN, messageID, subject, body, publishedAt, groupID, dedupID string) error
	FindMessageIDByDedup(ctx context.Context, topicARN, dedupID string) (messageID string, found bool, err error)
	ListMessagesByTopicARN(ctx context.Context, topicARN string) ([]StoredSNSMessage, error)
	ListRecentMessages(ctx context.Context, topicARN string, limit int) ([]StoredSNSMessage, error)
	CreateSubscription(ctx context.Context, sub StoredSNSSubscription) error
	DeleteSubscription(ctx context.Context, subscriptionARN string) error
	GetSubscription(ctx context.Context, subscriptionARN string) (*StoredSNSSubscription, error)
	ListSubscriptionsByTopicARN(ctx context.Context, topicARN string) ([]StoredSNSSubscription, error)
	ClearSNS(ctx context.Context) error
}
