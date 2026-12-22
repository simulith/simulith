package state

import "context"

// StoredQueue is persisted SQS queue metadata.
type StoredQueue struct {
	Name       string
	QueueURL   string
	Attributes []byte // JSON object
	CreatedAt  string // SQLite datetime of queue creation
	UpdatedAt  string // SQLite datetime of last SetQueueAttributes (optional)
	DeletedAt  string // RFC3339 UTC when DeleteQueue marked the queue deleting (optional)
}

// IsDeleting reports whether the queue is in the post-DeleteQueue tombstone window.
func (q *StoredQueue) IsDeleting() bool {
	return q != nil && q.DeletedAt != ""
}

// ActiveQueue loads a queue that accepts messages and attribute updates.
func ActiveQueue(ctx context.Context, store SQSStore, name string) (*StoredQueue, error) {
	q, err := store.GetQueue(ctx, name)
	if err != nil {
		return nil, err
	}
	if q.IsDeleting() {
		return nil, ErrQueueNotFound
	}
	return q, nil
}

// QueueMessageCounts holds approximate message counts for GetQueueAttributes.
type QueueMessageCounts struct {
	Available  int
	NotVisible int
	Delayed    int
}

// StoredMessage is a persisted SQS message awaiting receive.
type StoredMessage struct {
	MessageID       string
	QueueName       string
	Body            string
	Attributes      []byte // JSON object
	MD5Body         string
	DelaySeconds    int
	VisibleAfter    string
	ReceiveCount    int
	CreatedAt       string
	ReceiptHandle   string
	FirstReceivedAt string
	MessageGroupID  string
	SequenceNumber  string
	DeduplicationID string
}

// ListQueuesFilter selects queues for ListQueues.
type ListQueuesFilter struct {
	NamePrefix string
	MaxResults int // 0 = return up to 1000 without NextToken semantics
	Offset     int // pagination offset from NextToken
}

// ListQueuesPage is a page of queue URLs and an optional continuation token.
type ListQueuesPage struct {
	QueueURLs []string
	NextToken string
}

// SQSStore persists SQS queue metadata and messages.
type SQSStore interface {
	PutQueue(ctx context.Context, name, queueURL string, attributesJSON []byte) error
	GetQueue(ctx context.Context, name string) (*StoredQueue, error)
	UpdateQueueAttributes(ctx context.Context, queueName string, patch map[string]string) error
	DeleteQueue(ctx context.Context, queueName string) error
	ListQueues(ctx context.Context, filter ListQueuesFilter) (*ListQueuesPage, error)
	QueueExists(ctx context.Context, name string) (bool, error)
	GetQueueMessageCounts(ctx context.Context, queueName string) (QueueMessageCounts, error)
	PutMessage(ctx context.Context, msg StoredMessage) error
	// PutFIFOMessage stores a FIFO message with deduplication and per-group sequence allocation.
	PutFIFOMessage(ctx context.Context, msg StoredMessage, deduplicationID string) (messageID, sequenceNumber string, deduplicated bool, err error)
	GetMessage(ctx context.Context, messageID string) (*StoredMessage, error)
	ReceiveMessages(ctx context.Context, queueName string, max, visibilitySec int, fifo bool) ([]StoredMessage, error)
	DeleteMessage(ctx context.Context, queueName, receiptHandle string) (deleted bool, err error)
	ChangeMessageVisibility(ctx context.Context, queueName, receiptHandle string, visibilitySec int) error
	PurgeQueue(ctx context.Context, queueName string) error
	MoveVisibleMessages(ctx context.Context, sourceQueue, destQueue string) (int64, error)
	GetQueueTags(ctx context.Context, queueName string) (map[string]string, error)
	MergeQueueTags(ctx context.Context, queueName string, incoming map[string]string) error
	RemoveQueueTagKeys(ctx context.Context, queueName string, keys []string) error
}
