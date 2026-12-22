package snapshot

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/simulith/simulith/runtime/internal/state"
)

// Export reads the SQLite store and builds a snapshot document.
func Export(ctx context.Context, store *state.SQLiteStore) (*Document, error) {
	doc := NewDocument()

	tables, err := store.ListAllTables(ctx)
	if err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	for _, table := range tables {
		doc.DynamoDB.Tables = append(doc.DynamoDB.Tables, TableRow{
			Name:       table.Name,
			Definition: append(json.RawMessage(nil), table.Definition...),
		})
	}

	items, err := store.ListAllItems(ctx)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	for _, item := range items {
		doc.DynamoDB.Items = append(doc.DynamoDB.Items, ItemRow{
			TableName: item.TableName,
			ItemKey:   item.Key,
			Item:      append(json.RawMessage(nil), item.JSON...),
		})
	}

	streams, err := store.ListAllDynamoDBStreams(ctx)
	if err != nil {
		return nil, fmt.Errorf("list streams: %w", err)
	}
	for _, stream := range streams {
		row := StreamSnapshot{
			StreamArn:               stream.StreamArn,
			TableName:               stream.TableName,
			StreamLabel:             stream.StreamLabel,
			StreamStatus:            stream.StreamStatus,
			StreamViewType:          stream.StreamViewType,
			ShardID:                 stream.ShardID,
			StartingSequence:        stream.StartingSequence,
			EndingSequence:          stream.EndingSequence,
			NextSequence:            stream.NextSequence,
			KeySchemaJSON:           append(json.RawMessage(nil), stream.KeySchemaJSON...),
			CreationRequestDateTime: stream.CreationRequestDateTime,
		}
		records, err := store.ListAllDynamoDBStreamRecords(ctx, stream.StreamArn)
		if err != nil {
			return nil, fmt.Errorf("list stream records %q: %w", stream.StreamArn, err)
		}
		for _, rec := range records {
			row.Records = append(row.Records, StreamRecordSnapshot{
				SequenceNumber: rec.SequenceNumber,
				Record:         append(json.RawMessage(nil), rec.RecordJSON...),
			})
		}
		doc.DynamoDB.Streams = append(doc.DynamoDB.Streams, row)
	}

	queues, err := store.ListAllQueues(ctx)
	if err != nil {
		return nil, fmt.Errorf("list queues: %w", err)
	}
	for _, queue := range queues {
		row := QueueRow{Name: queue.Name, QueueURL: queue.QueueURL}
		if len(queue.Attributes) > 0 {
			var attrs map[string]string
			if err := json.Unmarshal(queue.Attributes, &attrs); err != nil {
				return nil, fmt.Errorf("queue %q attributes: %w", queue.Name, err)
			}
			row.Attributes = attrs
		}
		doc.SQS.Queues = append(doc.SQS.Queues, row)
	}

	messages, err := store.ListAllMessages(ctx)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	for _, msg := range messages {
		row := MessageRow{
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
			row.Attributes = append(json.RawMessage(nil), msg.Attributes...)
		}
		doc.SQS.Messages = append(doc.SQS.Messages, row)
	}

	params, err := store.ListAllParameters(ctx)
	if err != nil {
		return nil, fmt.Errorf("list ssm parameters: %w", err)
	}
	for _, param := range params {
		row := ParameterRow{
			Name:         param.Name,
			Type:         param.Type,
			Value:        param.Value,
			Version:      param.Version,
			LastModified: param.LastModified,
			DataType:     param.DataType,
			Tier:         param.Tier,
		}
		if len(param.TagsJSON) > 0 {
			var tags map[string]string
			if err := json.Unmarshal(param.TagsJSON, &tags); err != nil {
				return nil, fmt.Errorf("parameter %q tags: %w", param.Name, err)
			}
			row.Tags = tags
		}
		doc.SSM.Parameters = append(doc.SSM.Parameters, row)
	}

	if err := doc.Validate(); err != nil {
		return nil, err
	}
	return doc, nil
}

// WriteFile writes a snapshot document to path (creates parent directories).
func WriteFile(path string, doc *Document) error {
	if err := doc.Validate(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal snapshot: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create snapshot directory: %w", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return fmt.Errorf("write snapshot: %w", err)
	}
	return nil
}

// ReadFile loads and validates a snapshot document from path.
func ReadFile(path string) (*Document, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read snapshot: %w", err)
	}
	var doc Document
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse snapshot: %w", err)
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	return &doc, nil
}
