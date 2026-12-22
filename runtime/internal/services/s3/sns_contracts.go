package s3

import "context"

// SNSNotifier publishes S3 event notifications to SNS topics.
type SNSNotifier interface {
	PublishBucketNotification(ctx context.Context, topicARN string, message []byte)
}
