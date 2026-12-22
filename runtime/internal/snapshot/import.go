package snapshot

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/simulith/simulith/runtime/internal/state"
)

// RestoreOptions configures snapshot restore behavior.
type RestoreOptions struct {
	NoReset bool
}

// Restore applies a snapshot document to the SQLite store.
func Restore(ctx context.Context, store *state.SQLiteStore, doc *Document, opts RestoreOptions) error {
	if err := doc.Validate(); err != nil {
		return err
	}
	if !opts.NoReset {
		if err := store.ResetLocalState(ctx); err != nil {
			return fmt.Errorf("pre-clear state: %w", err)
		}
	}

	for _, table := range doc.DynamoDB.Tables {
		if err := store.PutTable(ctx, table.Name, table.Definition); err != nil {
			return fmt.Errorf("table %q: %w", table.Name, err)
		}
	}
	for _, item := range doc.DynamoDB.Items {
		if err := store.PutItem(ctx, item.TableName, item.ItemKey, item.Item); err != nil {
			return fmt.Errorf("item %q/%q: %w", item.TableName, item.ItemKey, err)
		}
	}
	for _, stream := range doc.DynamoDB.Streams {
		if err := store.PutDynamoDBStream(ctx, state.StoredDynamoDBStream{
			StreamArn:               stream.StreamArn,
			TableName:               stream.TableName,
			StreamLabel:             stream.StreamLabel,
			StreamStatus:            stream.StreamStatus,
			StreamViewType:          stream.StreamViewType,
			ShardID:                 stream.ShardID,
			StartingSequence:        stream.StartingSequence,
			EndingSequence:          stream.EndingSequence,
			NextSequence:            stream.NextSequence,
			KeySchemaJSON:           append([]byte(nil), stream.KeySchemaJSON...),
			CreationRequestDateTime: stream.CreationRequestDateTime,
		}); err != nil {
			return fmt.Errorf("stream %q: %w", stream.StreamArn, err)
		}
		for _, rec := range stream.Records {
			if err := store.PutDynamoDBStreamRecord(ctx, stream.StreamArn, rec.SequenceNumber, rec.Record); err != nil {
				return fmt.Errorf("stream record %q/%q: %w", stream.StreamArn, rec.SequenceNumber, err)
			}
		}
	}

	for _, queue := range doc.SQS.Queues {
		var attrsJSON []byte
		if len(queue.Attributes) > 0 {
			var err error
			attrsJSON, err = json.Marshal(queue.Attributes)
			if err != nil {
				return fmt.Errorf("queue %q: marshal attributes: %w", queue.Name, err)
			}
		}
		if err := store.PutQueue(ctx, queue.Name, queue.QueueURL, attrsJSON); err != nil {
			return fmt.Errorf("queue %q: %w", queue.Name, err)
		}
	}

	for _, msg := range doc.SQS.Messages {
		stored := state.StoredMessage{
			MessageID:       msg.MessageID,
			QueueName:       msg.QueueName,
			Body:            msg.Body,
			MD5Body:         msg.MD5Body,
			DelaySeconds:    msg.DelaySeconds,
			VisibleAfter:    msg.VisibleAfter,
			ReceiveCount:    msg.ReceiveCount,
			CreatedAt:       msg.CreatedAt,
			ReceiptHandle:   msg.ReceiptHandle,
			FirstReceivedAt: msg.FirstReceivedAt,
		}
		if len(msg.Attributes) > 0 {
			stored.Attributes = append([]byte(nil), msg.Attributes...)
		}
		if err := store.PutStoredMessage(ctx, stored); err != nil {
			return fmt.Errorf("message %q: %w", msg.MessageID, err)
		}
	}

	for _, param := range doc.SSM.Parameters {
		stored := state.StoredParameter{
			Name:         param.Name,
			Type:         param.Type,
			Value:        param.Value,
			Version:      param.Version,
			LastModified: param.LastModified,
			DataType:     param.DataType,
			Tier:         param.Tier,
		}
		if len(param.Tags) > 0 {
			tagsJSON, err := json.Marshal(param.Tags)
			if err != nil {
				return fmt.Errorf("parameter %q: marshal tags: %w", param.Name, err)
			}
			stored.TagsJSON = tagsJSON
		}
		if err := store.PutStoredParameter(ctx, stored); err != nil {
			return fmt.Errorf("parameter %q: %w", param.Name, err)
		}
	}

	return nil
}
