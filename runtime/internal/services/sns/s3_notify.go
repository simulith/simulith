package sns

import "context"

// S3Notifier publishes S3 event JSON to SNS topics (bucket notifications).
type S3Notifier struct {
	Handler *Handler
}

// PublishBucketNotification implements s3.SNSNotifier.
func (n S3Notifier) PublishBucketNotification(ctx context.Context, topicARN string, message []byte) {
	if n.Handler == nil || topicARN == "" || len(message) == 0 {
		return
	}
	_, _ = n.Handler.PublishToTopicARN(ctx, topicARN, "", string(message))
}
