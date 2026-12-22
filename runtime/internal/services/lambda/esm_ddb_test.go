package lambda

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func TestCreateEventSourceMapping_dynamoDBStream(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	store := h.Store.(*state.SQLiteStore)
	streamARN := seedTestDynamoDBStream(t, store)

	createFunctionWithZip(t, h, "stream-fn", "nodejs20.x", "index.handler", makeZip(t))
	body := fmt.Sprintf(`{"EventSourceArn":%q,"FunctionName":"stream-fn","BatchSize":10}`, streamARN)
	rec := doRequest(h, http.MethodPost, "/2015-03-31/event-source-mappings", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
}

func TestCreateEventSourceMapping_dynamoDBStreamMissing(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	createFunctionWithZip(t, h, "fn", "nodejs20.x", "index.handler", makeZip(t))
	body := `{"EventSourceArn":"arn:aws:dynamodb:us-east-1:000000000000:table/nope/stream/2026-01-01T00:00:00.000","FunctionName":"fn"}`
	rec := doRequest(h, http.MethodPost, "/2015-03-31/event-source-mappings", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

func TestESMPoller_invokesOnDynamoDBStreamRecord(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)
	store := h.Store.(*state.SQLiteStore)
	streamARN := seedTestDynamoDBStream(t, store)

	js := `exports.handler = async (event) => ({ records: event.Records.length, name: event.Records[0].eventName });`
	createFunctionWithZip(t, h, "ddb-fn", "nodejs20.x", "index.handler", makeZipWithJS(t, js))

	createBody := fmt.Sprintf(`{"EventSourceArn":%q,"FunctionName":"ddb-fn","BatchSize":10}`, streamARN)
	rec := doRequest(h, http.MethodPost, "/2015-03-31/event-source-mappings", createBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create esm: %d %s", rec.Code, rec.Body.String())
	}

	ctx := context.Background()
	err := store.AppendDynamoDBStreamRecord(ctx, streamARN, func(sequence string) ([]byte, error) {
		return json.Marshal(map[string]any{
			"eventID":   "1",
			"eventName": "INSERT",
			"eventSource": "aws:dynamodb",
			"dynamodb": map[string]any{
				"SequenceNumber": sequence,
				"Keys":           map[string]any{"id": map[string]string{"S": "a"}},
			},
		})
	})
	if err != nil {
		t.Fatalf("append stream record: %v", err)
	}

	p := &ESMPoller{handler: h, sqs: h.SQS.(state.SQSStore), logger: nil}
	p.pollOnce(ctx)

	mappings, err := store.ListEventSourceMappings(ctx, "ddb-fn")
	if err != nil || len(mappings) != 1 {
		t.Fatalf("list esm: %v len=%d", err, len(mappings))
	}
	if mappings[0].LastStreamSequence == "" {
		t.Fatal("expected stream checkpoint after invoke")
	}
}

func seedTestDynamoDBStream(t *testing.T, store *state.SQLiteStore) string {
	t.Helper()
	ctx := context.Background()
	streamARN := fmt.Sprintf("arn:aws:dynamodb:us-east-1:000000000000:table/esm-test/stream/%d", time.Now().UnixNano())
	if err := store.PutDynamoDBStream(ctx, state.StoredDynamoDBStream{
		StreamArn:               streamARN,
		TableName:               "esm-test",
		StreamLabel:             "esm-test-stream",
		StreamStatus:            "ENABLED",
		StreamViewType:          "NEW_IMAGE",
		ShardID:                 "shard-000000000000001",
		StartingSequence:        state.FormatDynamoDBSequence(1),
		NextSequence:            2,
		KeySchemaJSON:           []byte(`[{"AttributeName":"id","KeyType":"HASH"}]`),
		CreationRequestDateTime: float64(time.Now().UTC().Unix()),
	}); err != nil {
		t.Fatalf("PutDynamoDBStream: %v", err)
	}
	return streamARN
}
