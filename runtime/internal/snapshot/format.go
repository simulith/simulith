package snapshot

import (
	"encoding/json"
	"fmt"
	"time"
)

const (
	// Kind identifies snapshot JSON documents (distinct from seed fixtures).
	Kind = "simulith-snapshot"
	// FormatVersion is the supported snapshot schema version.
	FormatVersion = 1
	// DefaultFilePath is used when save omits --file.
	DefaultFilePath = ".simulith/snapshots/snapshot.json"
)

// Document is a v1 full-state snapshot.
type Document struct {
	Kind       string          `json:"kind"`
	Version    int             `json:"version"`
	ExportedAt string          `json:"exportedAt"`
	DynamoDB   DynamoDBSection `json:"dynamodb"`
	SQS        SQSSection      `json:"sqs"`
	SSM        SSMSection      `json:"ssm,omitempty"`
}

// DynamoDBSection holds exported DynamoDB state.
type DynamoDBSection struct {
	Tables  []TableRow       `json:"tables"`
	Items   []ItemRow        `json:"items"`
	Streams []StreamSnapshot `json:"streams,omitempty"`
}

// StreamSnapshot is one exported DynamoDB stream and its records.
type StreamSnapshot struct {
	StreamArn               string                 `json:"streamArn"`
	TableName               string                 `json:"tableName"`
	StreamLabel             string                 `json:"streamLabel"`
	StreamStatus            string                 `json:"streamStatus"`
	StreamViewType          string                 `json:"streamViewType"`
	ShardID                 string                 `json:"shardId"`
	StartingSequence        string                 `json:"startingSequence"`
	EndingSequence          string                 `json:"endingSequence,omitempty"`
	NextSequence            int64                  `json:"nextSequence"`
	KeySchemaJSON           json.RawMessage        `json:"keySchema"`
	CreationRequestDateTime float64                `json:"creationRequestDateTime"`
	Records                 []StreamRecordSnapshot `json:"records,omitempty"`
}

// StreamRecordSnapshot is one exported stream record.
type StreamRecordSnapshot struct {
	SequenceNumber string          `json:"sequenceNumber"`
	Record         json.RawMessage `json:"record"`
}

// TableRow is exported table metadata.
type TableRow struct {
	Name       string          `json:"name"`
	Definition json.RawMessage `json:"definition"`
}

// ItemRow is an exported item row.
type ItemRow struct {
	TableName string          `json:"tableName"`
	ItemKey   string          `json:"itemKey"`
	Item      json.RawMessage `json:"item"`
}

// SQSSection holds exported SQS state.
type SQSSection struct {
	Queues   []QueueRow   `json:"queues"`
	Messages []MessageRow `json:"messages"`
}

// QueueRow is exported queue metadata.
type QueueRow struct {
	Name       string            `json:"name"`
	QueueURL   string            `json:"queueUrl"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

// SSMSection holds exported SSM Parameter Store state.
type SSMSection struct {
	Parameters []ParameterRow `json:"parameters"`
}

// ParameterRow is an exported SSM parameter.
type ParameterRow struct {
	Name         string            `json:"name"`
	Type         string            `json:"type"`
	Value        string            `json:"value"`
	Version      int               `json:"version"`
	LastModified string            `json:"lastModified"`
	DataType     string            `json:"dataType,omitempty"`
	Tier         string            `json:"tier,omitempty"`
	Tags         map[string]string `json:"tags,omitempty"`
}

// MessageRow is an exported message row.
type MessageRow struct {
	MessageID       string          `json:"messageId"`
	QueueName       string          `json:"queueName"`
	Body            string          `json:"body"`
	MD5Body         string          `json:"md5Body"`
	DelaySeconds    int             `json:"delaySeconds"`
	VisibleAfter    string          `json:"visibleAfter"`
	ReceiveCount    int             `json:"receiveCount"`
	CreatedAt       string          `json:"createdAt,omitempty"`
	ReceiptHandle   string          `json:"receiptHandle,omitempty"`
	FirstReceivedAt string          `json:"firstReceivedAt,omitempty"`
	Attributes      json.RawMessage `json:"attributes,omitempty"`
}

// Validate checks document shape.
func (d *Document) Validate() error {
	if d.Kind != Kind {
		return fmt.Errorf("unsupported document kind %q (expected %q)", d.Kind, Kind)
	}
	if d.Version != FormatVersion {
		return fmt.Errorf("unsupported snapshot version %d (expected %d)", d.Version, FormatVersion)
	}
	for i, table := range d.DynamoDB.Tables {
		if table.Name == "" {
			return fmt.Errorf("dynamodb.tables[%d].name is required", i)
		}
		if len(table.Definition) == 0 {
			return fmt.Errorf("dynamodb.tables[%d].definition is required", i)
		}
	}
	for i, item := range d.DynamoDB.Items {
		if item.TableName == "" {
			return fmt.Errorf("dynamodb.items[%d].tableName is required", i)
		}
		if item.ItemKey == "" {
			return fmt.Errorf("dynamodb.items[%d].itemKey is required", i)
		}
		if len(item.Item) == 0 {
			return fmt.Errorf("dynamodb.items[%d].item is required", i)
		}
	}
	for i, stream := range d.DynamoDB.Streams {
		if stream.StreamArn == "" || stream.TableName == "" || stream.StreamLabel == "" {
			return fmt.Errorf("dynamodb.streams[%d] identity is required", i)
		}
		if stream.NextSequence < 1 || len(stream.KeySchemaJSON) == 0 {
			return fmt.Errorf("dynamodb.streams[%d] sequence and key schema are required", i)
		}
		for j, rec := range stream.Records {
			if rec.SequenceNumber == "" || len(rec.Record) == 0 {
				return fmt.Errorf("dynamodb.streams[%d].records[%d] is incomplete", i, j)
			}
		}
	}
	for i, queue := range d.SQS.Queues {
		if queue.Name == "" {
			return fmt.Errorf("sqs.queues[%d].name is required", i)
		}
		if queue.QueueURL == "" {
			return fmt.Errorf("sqs.queues[%d].queueUrl is required", i)
		}
	}
	for i, msg := range d.SQS.Messages {
		if msg.MessageID == "" {
			return fmt.Errorf("sqs.messages[%d].messageId is required", i)
		}
		if msg.QueueName == "" {
			return fmt.Errorf("sqs.messages[%d].queueName is required", i)
		}
		if msg.Body == "" {
			return fmt.Errorf("sqs.messages[%d].body is required", i)
		}
		if msg.MD5Body == "" {
			return fmt.Errorf("sqs.messages[%d].md5Body is required", i)
		}
		if msg.DelaySeconds < 0 || msg.DelaySeconds > 900 {
			return fmt.Errorf("sqs.messages[%d].delaySeconds must be 0-900", i)
		}
	}
	for i, param := range d.SSM.Parameters {
		if param.Name == "" {
			return fmt.Errorf("ssm.parameters[%d].name is required", i)
		}
		if param.Type == "" {
			return fmt.Errorf("ssm.parameters[%d].type is required", i)
		}
		if param.Version < 1 {
			return fmt.Errorf("ssm.parameters[%d].version must be >= 1", i)
		}
		if param.LastModified == "" {
			return fmt.Errorf("ssm.parameters[%d].lastModified is required", i)
		}
	}
	return nil
}

// NewDocument creates an empty validated document shell with metadata set.
func NewDocument() *Document {
	return &Document{
		Kind:       Kind,
		Version:    FormatVersion,
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		DynamoDB:   DynamoDBSection{Tables: []TableRow{}, Items: []ItemRow{}},
		SQS:        SQSSection{Queues: []QueueRow{}, Messages: []MessageRow{}},
		SSM:        SSMSection{Parameters: []ParameterRow{}},
	}
}
