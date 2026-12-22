package dynamodb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

// ServeStreamsOperation handles DynamoDB Streams JSON operations.
func (h *Handler) ServeStreamsOperation(w http.ResponseWriter, op contracts.Operation, body []byte) bool {
	switch op.Name {
	case "ListStreams":
		h.listStreams(w, op, body)
	case "DescribeStream":
		h.describeStream(w, op, body)
	case "GetShardIterator":
		h.getShardIterator(w, op, body)
	case "GetRecords":
		h.getRecords(w, op, body)
	default:
		return false
	}
	return true
}

func writeStreamsError(w http.ResponseWriter, protocol contracts.JSONProtocol, fault awserrors.Fault) {
	awserrors.Write(w, protocol, streamsServiceNS, fault)
}

func streamsNotFound(message string) awserrors.Fault {
	return awserrors.ServiceFault("ResourceNotFoundException", message, http.StatusBadRequest, nil)
}

type listStreamsInput struct {
	TableName               string `json:"TableName,omitempty"`
	Limit                   *int   `json:"Limit,omitempty"`
	ExclusiveStartStreamArn string `json:"ExclusiveStartStreamArn,omitempty"`
}

type describeStreamInput struct {
	StreamArn             string `json:"StreamArn"`
	Limit                 *int   `json:"Limit,omitempty"`
	ExclusiveStartShardId string `json:"ExclusiveStartShardId,omitempty"`
}

type getShardIteratorInput struct {
	StreamArn         string `json:"StreamArn"`
	ShardId           string `json:"ShardId"`
	ShardIteratorType string `json:"ShardIteratorType"`
	SequenceNumber    string `json:"SequenceNumber,omitempty"`
}

type getRecordsInput struct {
	ShardIterator string `json:"ShardIterator"`
	Limit         *int   `json:"Limit,omitempty"`
}

func (h *Handler) listStreams(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var input listStreamsInput
	if err := json.Unmarshal(body, &input); err != nil {
		writeStreamsError(w, op.Protocol, awserrors.Validation("invalid ListStreams request"))
		return
	}
	limit := 100
	if input.Limit != nil {
		if *input.Limit < 1 || *input.Limit > 100 {
			writeStreamsError(w, op.Protocol, awserrors.Validation("Limit must be between 1 and 100"))
			return
		}
		limit = *input.Limit
	}
	tableName := normalizeTableName(input.TableName)
	streams, err := h.Store.ListDynamoDBStreams(context.Background(), tableName, strings.TrimSpace(input.ExclusiveStartStreamArn), limit+1)
	if err != nil {
		writeStreamsError(w, op.Protocol, awserrors.Validation("failed to list streams"))
		return
	}
	var last string
	if len(streams) > limit {
		streams = streams[:limit]
		last = streams[len(streams)-1].StreamArn
	}
	out := make([]map[string]any, 0, len(streams))
	for _, stream := range streams {
		out = append(out, map[string]any{
			"StreamArn":   stream.StreamArn,
			"StreamLabel": stream.StreamLabel,
			"TableName":   stream.TableName,
		})
	}
	payload := map[string]any{"Streams": out}
	if last != "" {
		payload["LastEvaluatedStreamArn"] = last
	}
	writeJSON(w, op.Protocol, payload)
}

func (h *Handler) describeStream(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var input describeStreamInput
	if err := json.Unmarshal(body, &input); err != nil {
		writeStreamsError(w, op.Protocol, awserrors.Validation("invalid DescribeStream request"))
		return
	}
	arn := strings.TrimSpace(input.StreamArn)
	if arn == "" {
		writeStreamsError(w, op.Protocol, awserrors.Validation("StreamArn is required"))
		return
	}
	if input.Limit != nil && (*input.Limit < 1 || *input.Limit > 100) {
		writeStreamsError(w, op.Protocol, awserrors.Validation("Limit must be between 1 and 100"))
		return
	}
	stream, err := h.Store.GetDynamoDBStream(context.Background(), arn)
	if err != nil {
		if errors.Is(err, state.ErrStreamNotFound) {
			writeStreamsError(w, op.Protocol, streamsNotFound("Requested resource not found: Stream: "+arn))
			return
		}
		writeStreamsError(w, op.Protocol, awserrors.Validation("failed to load stream"))
		return
	}
	var keySchema []KeySchemaElement
	if err := json.Unmarshal(stream.KeySchemaJSON, &keySchema); err != nil {
		writeStreamsError(w, op.Protocol, awserrors.Validation("corrupt stream metadata"))
		return
	}
	shards := []any{}
	start := strings.TrimSpace(input.ExclusiveStartShardId)
	switch {
	case start == "":
		shards = []any{shardDescription(stream)}
	case start == stream.ShardID:
		shards = []any{}
	default:
		writeStreamsError(w, op.Protocol, awserrors.Validation("ExclusiveStartShardId is invalid"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"StreamDescription": map[string]any{
			"StreamArn":               stream.StreamArn,
			"StreamLabel":             stream.StreamLabel,
			"StreamStatus":            stream.StreamStatus,
			"StreamViewType":          stream.StreamViewType,
			"CreationRequestDateTime": stream.CreationRequestDateTime,
			"TableName":               stream.TableName,
			"KeySchema":               keySchema,
			"Shards":                  shards,
		},
	})
}

func shardDescription(stream state.StoredDynamoDBStream) map[string]any {
	seq := map[string]any{
		"StartingSequenceNumber": stream.StartingSequence,
	}
	if stream.StreamStatus != "ENABLED" && stream.EndingSequence != "" {
		seq["EndingSequenceNumber"] = stream.EndingSequence
	}
	return map[string]any{
		"ShardId":             stream.ShardID,
		"SequenceNumberRange": seq,
	}
}

func (h *Handler) getShardIterator(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var input getShardIteratorInput
	if err := json.Unmarshal(body, &input); err != nil {
		writeStreamsError(w, op.Protocol, awserrors.Validation("invalid GetShardIterator request"))
		return
	}
	arn := strings.TrimSpace(input.StreamArn)
	shardID := strings.TrimSpace(input.ShardId)
	kind := strings.TrimSpace(input.ShardIteratorType)
	if arn == "" || shardID == "" || kind == "" {
		writeStreamsError(w, op.Protocol, awserrors.Validation("StreamArn, ShardId, and ShardIteratorType are required"))
		return
	}
	stream, err := h.Store.GetDynamoDBStream(context.Background(), arn)
	if err != nil {
		if errors.Is(err, state.ErrStreamNotFound) {
			writeStreamsError(w, op.Protocol, streamsNotFound("Requested resource not found: Stream: "+arn))
			return
		}
		writeStreamsError(w, op.Protocol, awserrors.Validation("failed to load stream"))
		return
	}
	if shardID != stream.ShardID {
		writeStreamsError(w, op.Protocol, streamsNotFound(fmt.Sprintf("Shard %s in stream %s not found", shardID, arn)))
		return
	}
	after, fault, ok := iteratorAfter(stream, kind, input.SequenceNumber)
	if !ok {
		writeStreamsError(w, op.Protocol, fault)
		return
	}
	token, err := encodeStreamCursor(streamCursor{Arn: arn, Shard: shardID, After: after})
	if err != nil {
		writeStreamsError(w, op.Protocol, awserrors.Validation("failed to encode shard iterator"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{"ShardIterator": token})
}

func iteratorAfter(stream state.StoredDynamoDBStream, kind, sequence string) (string, awserrors.Fault, bool) {
	start, err := parseStreamSequence(stream.StartingSequence)
	if err != nil {
		return "", awserrors.Validation("corrupt stream metadata"), false
	}
	switch kind {
	case "TRIM_HORIZON":
		return "", awserrors.Fault{}, true
	case "LATEST":
		if stream.NextSequence <= 1 {
			return "", awserrors.Fault{}, true
		}
		return state.FormatDynamoDBSequence(stream.NextSequence - 1), awserrors.Fault{}, true
	case "AT_SEQUENCE_NUMBER", "AFTER_SEQUENCE_NUMBER":
		n, err := parseStreamSequence(sequence)
		if err != nil {
			return "", awserrors.Validation(err.Error()), false
		}
		if kind == "AT_SEQUENCE_NUMBER" && n < start {
			return "", awserrors.ServiceFault("TrimmedDataAccessException", "Requested sequence number is trimmed", http.StatusBadRequest, nil), false
		}
		if kind == "AFTER_SEQUENCE_NUMBER" && n < start-1 {
			return "", awserrors.ServiceFault("TrimmedDataAccessException", "Requested sequence number is trimmed", http.StatusBadRequest, nil), false
		}
		if kind == "AT_SEQUENCE_NUMBER" {
			if n <= 1 {
				return "", awserrors.Fault{}, true
			}
			return state.FormatDynamoDBSequence(n - 1), awserrors.Fault{}, true
		}
		return state.FormatDynamoDBSequence(n), awserrors.Fault{}, true
	default:
		return "", awserrors.Validation("unsupported ShardIteratorType " + kind), false
	}
}

func (h *Handler) getRecords(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var input getRecordsInput
	if err := json.Unmarshal(body, &input); err != nil {
		writeStreamsError(w, op.Protocol, awserrors.Validation("invalid GetRecords request"))
		return
	}
	token := strings.TrimSpace(input.ShardIterator)
	if token == "" {
		writeStreamsError(w, op.Protocol, awserrors.Validation("ShardIterator is required"))
		return
	}
	limit := 1000
	if input.Limit != nil {
		if *input.Limit < 1 || *input.Limit > 1000 {
			writeStreamsError(w, op.Protocol, awserrors.Validation("Limit must be between 1 and 1000"))
			return
		}
		limit = *input.Limit
	}
	cursor, err := decodeStreamCursor(token)
	if err != nil {
		writeStreamsError(w, op.Protocol, awserrors.ServiceFault("ExpiredIteratorException", "Shard iterator is invalid", http.StatusBadRequest, nil))
		return
	}
	stream, err := h.Store.GetDynamoDBStream(context.Background(), cursor.Arn)
	if err != nil {
		if errors.Is(err, state.ErrStreamNotFound) {
			writeStreamsError(w, op.Protocol, awserrors.ServiceFault("ExpiredIteratorException", "Shard iterator is invalid", http.StatusBadRequest, nil))
			return
		}
		writeStreamsError(w, op.Protocol, awserrors.Validation("failed to load stream"))
		return
	}
	if cursor.Shard != stream.ShardID {
		writeStreamsError(w, op.Protocol, awserrors.ServiceFault("ExpiredIteratorException", "Shard iterator is invalid", http.StatusBadRequest, nil))
		return
	}
	rows, err := h.Store.ListDynamoDBStreamRecords(context.Background(), cursor.Arn, cursor.After, limit)
	if err != nil {
		writeStreamsError(w, op.Protocol, awserrors.Validation("failed to load stream records"))
		return
	}
	records := make([]json.RawMessage, 0, len(rows))
	last := cursor.After
	for _, row := range rows {
		records = append(records, append(json.RawMessage(nil), row.RecordJSON...))
		last = row.SequenceNumber
	}
	payload := map[string]any{
		"Records":            records,
		"MillisBehindLatest": 0,
	}
	if !shardExhausted(stream, len(rows), last) {
		next, err := encodeStreamCursor(streamCursor{Arn: cursor.Arn, Shard: cursor.Shard, After: last})
		if err != nil {
			writeStreamsError(w, op.Protocol, awserrors.Validation("failed to encode shard iterator"))
			return
		}
		payload["NextShardIterator"] = next
	}
	writeJSON(w, op.Protocol, payload)
}

func shardExhausted(stream state.StoredDynamoDBStream, returned int, last string) bool {
	if stream.StreamStatus == "ENABLED" {
		return false
	}
	if returned == 0 {
		return true
	}
	if stream.EndingSequence == "" {
		return true
	}
	return last >= stream.EndingSequence
}
