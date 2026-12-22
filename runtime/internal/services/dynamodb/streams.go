package dynamodb

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	streamShardID     = "shardId-00000000000000000000-00000000"
	streamEventSource = "aws:dynamodb"
	streamsServiceNS  = "com.amazonaws.dynamodbstreams"
)

func validStreamViewType(view string) bool {
	switch view {
	case "KEYS_ONLY", "NEW_IMAGE", "OLD_IMAGE", "NEW_AND_OLD_IMAGES":
		return true
	default:
		return false
	}
}

func streamViewType(desc TableDescription) string {
	if desc.StreamSpecification == nil {
		return ""
	}
	view, _ := desc.StreamSpecification["StreamViewType"].(string)
	return strings.TrimSpace(view)
}

func (h *Handler) assignStream(desc *TableDescription) (state.StoredDynamoDBStream, error) {
	view := streamViewType(*desc)
	if !validStreamViewType(view) {
		return state.StoredDynamoDBStream{}, fmt.Errorf("StreamViewType is required and must be KEYS_ONLY, NEW_IMAGE, OLD_IMAGE, or NEW_AND_OLD_IMAGES")
	}
	created := time.Now().UTC()
	label := created.Format("2006-01-02T15:04:05.000000000")
	arn := desc.TableArn + "/stream/" + label
	keyJSON, err := json.Marshal(desc.KeySchema)
	if err != nil {
		return state.StoredDynamoDBStream{}, fmt.Errorf("failed to serialize key schema")
	}
	desc.LatestStreamArn = arn
	desc.StreamSpecification = map[string]any{
		"StreamEnabled":  true,
		"StreamViewType": view,
	}
	return state.StoredDynamoDBStream{
		StreamArn:               arn,
		TableName:               desc.TableName,
		StreamLabel:             label,
		StreamStatus:            "ENABLED",
		StreamViewType:          view,
		ShardID:                 streamShardID,
		StartingSequence:        state.FormatDynamoDBSequence(1),
		NextSequence:            1,
		KeySchemaJSON:           keyJSON,
		CreationRequestDateTime: float64(created.Unix()) + float64(created.Nanosecond())/1e9,
	}, nil
}

func (h *Handler) closeStream(ctx context.Context, streamArn string) error {
	stream, err := h.Store.GetDynamoDBStream(ctx, streamArn)
	if err != nil {
		if errors.Is(err, state.ErrStreamNotFound) {
			return nil
		}
		return err
	}
	ending := stream.StartingSequence
	if stream.NextSequence > 1 {
		ending = state.FormatDynamoDBSequence(stream.NextSequence - 1)
	}
	err = h.Store.CloseDynamoDBStream(ctx, streamArn, ending)
	if errors.Is(err, state.ErrStreamNotFound) {
		return nil
	}
	return err
}

func (h *Handler) emitStreamRecord(desc TableDescription, eventName string, before map[string]json.RawMessage, beforeFound bool, after map[string]json.RawMessage) error {
	if desc.LatestStreamArn == "" || !streamEnabled(desc.StreamSpecification) {
		return nil
	}
	if eventName == "REMOVE" && !beforeFound {
		return nil
	}
	err := h.Store.AppendDynamoDBStreamRecord(context.Background(), desc.LatestStreamArn, func(sequence string) ([]byte, error) {
		return buildStreamRecordJSON(h.Region, desc, eventName, sequence, before, beforeFound, after)
	})
	if errors.Is(err, state.ErrStreamNotFound) {
		return nil
	}
	return err
}

type streamRecord struct {
	EventID        string          `json:"eventID"`
	EventName      string          `json:"eventName"`
	EventVersion   string          `json:"eventVersion"`
	EventSource    string          `json:"eventSource"`
	AWSRegion      string          `json:"awsRegion"`
	DynamoDB       streamRecordDDB `json:"dynamodb"`
	EventSourceARN string          `json:"eventSourceARN"`
}

type streamRecordDDB struct {
	ApproximateCreationDateTime float64                    `json:"ApproximateCreationDateTime"`
	Keys                        map[string]json.RawMessage `json:"Keys"`
	NewImage                    map[string]json.RawMessage `json:"NewImage,omitempty"`
	OldImage                    map[string]json.RawMessage `json:"OldImage,omitempty"`
	SequenceNumber              string                     `json:"SequenceNumber"`
	SizeBytes                   int                        `json:"SizeBytes"`
	StreamViewType              string                     `json:"StreamViewType"`
}

func buildStreamRecordJSON(region string, desc TableDescription, eventName, sequence string, before map[string]json.RawMessage, beforeFound bool, after map[string]json.RawMessage) ([]byte, error) {
	if region == "" {
		region = "us-east-1"
	}
	source := after
	if len(source) == 0 {
		source = before
	}
	keys, err := projectKeyAttributes(desc, source)
	if err != nil {
		return nil, err
	}
	view := streamViewType(desc)
	ddb := streamRecordDDB{
		ApproximateCreationDateTime: float64(time.Now().UTC().UnixNano()) / 1e9,
		Keys:                        keys,
		SequenceNumber:              sequence,
		SizeBytes:                   imageSize(after, before),
		StreamViewType:              view,
	}
	switch view {
	case "NEW_IMAGE":
		if eventName != "REMOVE" {
			ddb.NewImage = after
		}
	case "OLD_IMAGE":
		if beforeFound {
			ddb.OldImage = before
		}
	case "NEW_AND_OLD_IMAGES":
		if eventName != "REMOVE" {
			ddb.NewImage = after
		}
		if beforeFound {
			ddb.OldImage = before
		}
	}
	id, err := newStreamEventID()
	if err != nil {
		return nil, err
	}
	return json.Marshal(streamRecord{
		EventID:        id,
		EventName:      eventName,
		EventVersion:   "1.1",
		EventSource:    streamEventSource,
		AWSRegion:      region,
		DynamoDB:       ddb,
		EventSourceARN: desc.LatestStreamArn,
	})
}

func projectKeyAttributes(desc TableDescription, image map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	names, err := keyAttributeNames(desc.KeySchema)
	if err != nil {
		return nil, err
	}
	out := make(map[string]json.RawMessage, len(names))
	for _, name := range names {
		raw, ok := image[name]
		if !ok {
			return nil, fmt.Errorf("missing key attribute %q", name)
		}
		out[name] = append(json.RawMessage(nil), raw...)
	}
	return out, nil
}

func imageSize(after, before map[string]json.RawMessage) int {
	src := after
	if len(src) == 0 {
		src = before
	}
	if len(src) == 0 {
		return 0
	}
	raw, err := json.Marshal(src)
	if err != nil {
		return 0
	}
	return len(raw)
}

func newStreamEventID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

type streamCursor struct {
	Arn   string `json:"a"`
	Shard string `json:"s"`
	After string `json:"q"`
}

func encodeStreamCursor(c streamCursor) (string, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func decodeStreamCursor(token string) (streamCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(token))
	if err != nil {
		return streamCursor{}, err
	}
	var c streamCursor
	if err := json.Unmarshal(raw, &c); err != nil {
		return streamCursor{}, err
	}
	if c.Arn == "" || c.Shard == "" {
		return streamCursor{}, fmt.Errorf("invalid iterator")
	}
	return c, nil
}

func parseStreamSequence(raw string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 21 {
		return 0, fmt.Errorf("SequenceNumber is invalid")
	}
	for _, r := range raw {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("SequenceNumber is invalid")
		}
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("SequenceNumber is invalid")
	}
	return n, nil
}
