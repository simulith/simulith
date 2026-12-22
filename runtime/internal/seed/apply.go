package seed

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/simulith/simulith/runtime/internal/services/dynamodb"
	"github.com/simulith/simulith/runtime/internal/services/rds"
	"github.com/simulith/simulith/runtime/internal/services/sqs"
	"github.com/simulith/simulith/runtime/internal/state"
)

const defaultAccountID = "000000000000"

// ApplyOptions configures fixture application.
type ApplyOptions struct {
	Region     string
	AccountID  string
	Host       string
	Port       string
	RDSSidecar rds.Sidecar
}

// Apply writes fixture data to the SQLite store.
func Apply(ctx context.Context, store *state.SQLiteStore, fixture *Fixture, opts ApplyOptions) error {
	if opts.Region == "" {
		opts.Region = "us-east-1"
	}
	if opts.AccountID == "" {
		opts.AccountID = defaultAccountID
	}
	if opts.Host == "" {
		opts.Host = "127.0.0.1"
	}
	if opts.Port == "" {
		opts.Port = "4566"
	}

	for _, table := range fixture.DynamoDB.Tables {
		storedJSON, err := dynamodb.PrepareTableStorageJSON(table.Definition, opts.Region)
		if err != nil {
			return fmt.Errorf("table %q: %w", table.Name, err)
		}
		if err := store.PutTable(ctx, table.Name, storedJSON); err != nil {
			return fmt.Errorf("table %q: %w", table.Name, err)
		}
		for i, item := range table.Items {
			itemKey, err := dynamodb.ItemStorageKey(storedJSON, item)
			if err != nil {
				return fmt.Errorf("table %q item[%d]: %w", table.Name, i, err)
			}
			itemJSON, err := json.Marshal(item)
			if err != nil {
				return fmt.Errorf("table %q item[%d]: marshal item: %w", table.Name, i, err)
			}
			if err := store.PutItem(ctx, table.Name, itemKey, itemJSON); err != nil {
				return fmt.Errorf("table %q item[%d]: %w", table.Name, i, err)
			}
		}
	}

	for _, queue := range fixture.SQS.Queues {
		queueURL := queue.QueueURL
		if queueURL == "" {
			queueURL = fmt.Sprintf("http://%s:%s/%s/%s", opts.Host, opts.Port, opts.AccountID, queue.Name)
		}
		var attrsJSON []byte
		if len(queue.Attributes) > 0 {
			var err error
			attrsJSON, err = json.Marshal(queue.Attributes)
			if err != nil {
				return fmt.Errorf("queue %q: marshal attributes: %w", queue.Name, err)
			}
		}
		if err := store.PutQueue(ctx, queue.Name, queueURL, attrsJSON); err != nil {
			return fmt.Errorf("queue %q: %w", queue.Name, err)
		}

		for i, msg := range queue.Messages {
			messageID, err := sqs.NewMessageID()
			if err != nil {
				return fmt.Errorf("queue %q message[%d]: %w", queue.Name, i, err)
			}
			md5Body := sqs.MD5OfBody(msg.Body)
			if err := store.PutMessage(ctx, state.StoredMessage{
				MessageID:    messageID,
				QueueName:    queue.Name,
				Body:         msg.Body,
				MD5Body:      md5Body,
				DelaySeconds: msg.DelaySeconds,
				VisibleAfter: sqs.VisibleAfterUTC(msg.DelaySeconds),
			}); err != nil {
				return fmt.Errorf("queue %q message[%d]: %w", queue.Name, i, err)
			}
		}
	}

	for i, param := range fixture.SSM.Parameters {
		stored := state.StoredParameter{
			Name:     param.Name,
			Type:     param.Type,
			Value:    param.Value,
			DataType: param.DataType,
		}
		if param.Version > 0 {
			stored.Version = param.Version
		} else {
			stored.Version = 1
		}
		if param.LastModified != "" {
			stored.LastModified = param.LastModified
		} else {
			stored.LastModified = time.Now().UTC().Format(time.RFC3339)
		}
		if len(param.Tags) > 0 {
			tagsJSON, err := json.Marshal(param.Tags)
			if err != nil {
				return fmt.Errorf("parameter %q: marshal tags: %w", param.Name, err)
			}
			stored.TagsJSON = tagsJSON
		}
		if err := store.PutStoredParameter(ctx, stored); err != nil {
			return fmt.Errorf("ssm.parameters[%d] %q: %w", i, param.Name, err)
		}
	}

	for _, bucket := range fixture.S3.Buckets {
		if _, err := store.CreateBucket(ctx, bucket.Name); err != nil {
			return fmt.Errorf("s3 bucket %q: %w", bucket.Name, err)
		}
		for i, obj := range bucket.Objects {
			if _, err := store.PutObject(ctx, bucket.Name, obj.Key, []byte(obj.Body), obj.ContentType); err != nil {
				return fmt.Errorf("s3 bucket %q object[%d] %q: %w", bucket.Name, i, obj.Key, err)
			}
		}
	}

	if err := applyLambda(ctx, store, fixture.Lambda, opts); err != nil {
		return err
	}

	if err := applyCloudWatchLogs(ctx, store, fixture.CloudWatchLogs, opts); err != nil {
		return err
	}

	if err := applyLambdaEventSourceMappings(ctx, store, fixture.Lambda.EventSourceMappings); err != nil {
		return err
	}

	if err := applyS3Notifications(ctx, store, fixture.S3, opts); err != nil {
		return err
	}

	if err := applyAPIGateway(ctx, store, fixture.APIGateway, opts); err != nil {
		return err
	}

	if err := applySecretsManager(ctx, store, fixture.SecretsManager, opts); err != nil {
		return err
	}

	if err := applyEventBridge(ctx, store, fixture.EventBridge, opts); err != nil {
		return err
	}

	if err := applyCognito(ctx, store, fixture.Cognito, opts); err != nil {
		return err
	}

	if err := applySES(ctx, store, fixture.SES); err != nil {
		return err
	}

	if err := applySNS(ctx, store, fixture.SNS, opts); err != nil {
		return err
	}

	if err := applyVPC(ctx, store, fixture.VPC, opts); err != nil {
		return err
	}

	if err := applyRDS(ctx, store, fixture.RDS, opts); err != nil {
		return err
	}

	if err := applyKMS(ctx, store, fixture.KMS, opts); err != nil {
		return err
	}

	if err := applyIAM(ctx, store, fixture.IAM, opts); err != nil {
		return err
	}

	if err := applyRoute53(ctx, store, fixture.Route53); err != nil {
		return err
	}

	if err := applyACM(ctx, store, fixture.ACM, opts); err != nil {
		return err
	}

	if err := applyCloudFront(ctx, store, fixture.CloudFront, opts); err != nil {
		return err
	}

	return nil
}
