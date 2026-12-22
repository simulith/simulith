package state

import (
	"context"
	"testing"
)

func TestS3Store_bucketNotification_putGet(t *testing.T) {
	store := openS3TestStore(t)
	ctx := context.Background()

	if _, err := store.CreateBucket(ctx, "notify-bucket"); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}

	cfg := S3NotificationConfiguration{
		LambdaFunctionConfigurations: []S3LambdaFunctionConfiguration{
			{
				ID:                "cfg1",
				LambdaFunctionArn: "arn:aws:lambda:us-east-1:000000000000:function:demo-fn",
				Events:            []string{"s3:ObjectCreated:*"},
				FilterPrefix:      "uploads/",
			},
		},
	}
	if err := store.PutBucketNotificationConfiguration(ctx, "notify-bucket", cfg); err != nil {
		t.Fatalf("PutBucketNotificationConfiguration: %v", err)
	}

	got, err := store.GetBucketNotificationConfiguration(ctx, "notify-bucket")
	if err != nil {
		t.Fatalf("GetBucketNotificationConfiguration: %v", err)
	}
	if len(got.LambdaFunctionConfigurations) != 1 {
		t.Fatalf("got %+v", got)
	}
	if got.LambdaFunctionConfigurations[0].LambdaFunctionArn != cfg.LambdaFunctionConfigurations[0].LambdaFunctionArn {
		t.Fatalf("arn mismatch: %+v", got)
	}

	if err := store.PutBucketNotificationConfiguration(ctx, "notify-bucket", S3NotificationConfiguration{}); err != nil {
		t.Fatalf("clear: %v", err)
	}
	got, err = store.GetBucketNotificationConfiguration(ctx, "notify-bucket")
	if err != nil {
		t.Fatalf("Get after clear: %v", err)
	}
	if len(got.LambdaFunctionConfigurations) != 0 {
		t.Fatalf("expected empty, got %+v", got)
	}
}
