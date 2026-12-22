package s3

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) dispatchObjectCreatedNotifications(ctx context.Context, bucket, key string, obj state.S3Object, eventName string) {
	if h.Store == nil {
		return
	}

	cfg, err := h.Store.GetBucketNotificationConfiguration(ctx, bucket)
	if err != nil {
		return
	}
	if len(cfg.LambdaFunctionConfigurations) == 0 && len(cfg.TopicConfigurations) == 0 {
		return
	}

	for _, tc := range cfg.TopicConfigurations {
		if !notificationEventMatches(tc.Events, eventName) {
			continue
		}
		if !notificationKeyMatches(key, tc.FilterPrefix, tc.FilterSuffix) {
			continue
		}
		if h.SNS == nil || strings.TrimSpace(tc.TopicArn) == "" {
			continue
		}
		eventJSON, err := buildS3ObjectCreatedEvent(h.Region, h.AccountID, h.OwnerID, bucket, key, obj, eventName, tc.ID)
		if err != nil {
			if h.Logger != nil {
				h.Logger.Error("s3 notification: build SNS event failed", "bucket", bucket, "key", key, "error", err)
			}
			continue
		}
		h.SNS.PublishBucketNotification(ctx, tc.TopicArn, eventJSON)
	}

	for _, lc := range cfg.LambdaFunctionConfigurations {
		if !notificationEventMatches(lc.Events, eventName) {
			continue
		}
		if !notificationKeyMatches(key, lc.FilterPrefix, lc.FilterSuffix) {
			continue
		}
		fnName := parseLambdaFunctionName(lc.LambdaFunctionArn)
		if fnName == "" {
			continue
		}

		eventJSON, err := buildS3ObjectCreatedEvent(h.Region, h.AccountID, h.OwnerID, bucket, key, obj, eventName, lc.ID)
		if err != nil {
			if h.Logger != nil {
				h.Logger.Error("s3 notification: build event failed", "bucket", bucket, "key", key, "error", err)
			}
			continue
		}
		h.Lambda.InvokeAsync(ctx, fnName, eventJSON)
	}
}

func notificationEventMatches(configured []string, eventName string) bool {
	full := "s3:" + eventName
	for _, e := range configured {
		e = strings.TrimSpace(e)
		if e == full {
			return true
		}
		if e == "s3:ObjectCreated:*" && strings.HasPrefix(full, "s3:ObjectCreated:") {
			return true
		}
	}
	return false
}

func notificationKeyMatches(key, prefix, suffix string) bool {
	if prefix != "" && !strings.HasPrefix(key, prefix) {
		return false
	}
	if suffix != "" && !strings.HasSuffix(key, suffix) {
		return false
	}
	return true
}

func parseLambdaFunctionName(arn string) string {
	const marker = ":function:"
	if i := strings.Index(arn, marker); i >= 0 {
		rest := arn[i+len(marker):]
		if j := strings.Index(rest, ":"); j >= 0 {
			return rest[:j]
		}
		return rest
	}
	return strings.TrimSpace(arn)
}

func buildS3ObjectCreatedEvent(region, accountID, ownerID, bucket, key string, obj state.S3Object, eventName, configID string) ([]byte, error) {
	if region == "" {
		region = "us-east-1"
	}
	if accountID == "" {
		accountID = defaultAccountID
	}
	if ownerID == "" {
		ownerID = defaultOwnerID
	}
	now := time.Now().UTC()
	record := map[string]any{
		"eventVersion": "2.1",
		"eventSource":  "aws:s3",
		"awsRegion":    region,
		"eventTime":    now.Format("2006-01-02T15:04:05.000Z"),
		"eventName":    eventName,
		"userIdentity": map[string]string{
			"principalId": "SIMULITH",
		},
		"requestParameters": map[string]string{
			"sourceIPAddress": "127.0.0.1",
		},
		"responseElements": map[string]string{
			"x-amz-request-id": fmt.Sprintf("SIMULITH-%d", now.UnixNano()),
		},
		"s3": map[string]any{
			"s3SchemaVersion": "1.0",
			"configurationId": configID,
			"bucket": map[string]any{
				"name": bucket,
				"ownerIdentity": map[string]string{
					"principalId": ownerID,
				},
				"arn": fmt.Sprintf("arn:aws:s3:::%s", bucket),
			},
			"object": map[string]any{
				"key":       key,
				"size":      obj.Size,
				"eTag":      formatETag(obj.ETag),
				"sequencer": fmt.Sprintf("%016X", now.UnixNano()),
			},
		},
	}
	_ = accountID
	return json.Marshal(map[string]any{"Records": []map[string]any{record}})
}
