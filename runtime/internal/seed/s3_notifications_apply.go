package seed

import (
	"context"
	"fmt"

	"github.com/simulith/simulith/runtime/internal/state"
)

func applyS3Notifications(ctx context.Context, store *state.SQLiteStore, fixture S3Fixture, opts ApplyOptions) error {
	for _, bucket := range fixture.Buckets {
		if bucket.Notification == nil || len(bucket.Notification.LambdaFunctionConfigurations) == 0 {
			continue
		}
		cfg := state.S3NotificationConfiguration{
			LambdaFunctionConfigurations: make([]state.S3LambdaFunctionConfiguration, 0, len(bucket.Notification.LambdaFunctionConfigurations)),
		}
		for i, lc := range bucket.Notification.LambdaFunctionConfigurations {
			arn := lc.LambdaFunctionArn
			if arn == "" && lc.FunctionName != "" {
				arn = lambdaFunctionArn(opts.Region, opts.AccountID, lc.FunctionName)
			}
			if arn == "" {
				return fmt.Errorf("s3 bucket %q notification[%d]: lambdaFunctionArn or functionName required", bucket.Name, i)
			}
			events := lc.Events
			if len(events) == 0 {
				events = []string{"s3:ObjectCreated:*"}
			}
			cfg.LambdaFunctionConfigurations = append(cfg.LambdaFunctionConfigurations, state.S3LambdaFunctionConfiguration{
				ID:                lc.ID,
				LambdaFunctionArn: arn,
				Events:            events,
				FilterPrefix:      lc.FilterPrefix,
				FilterSuffix:      lc.FilterSuffix,
			})
		}
		if err := store.PutBucketNotificationConfiguration(ctx, bucket.Name, cfg); err != nil {
			return fmt.Errorf("s3 bucket %q notification: %w", bucket.Name, err)
		}
	}
	return nil
}
