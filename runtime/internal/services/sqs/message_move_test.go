package sqs_test

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/services/sqs"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestStartMessageMoveTask_redrivesVisibleMessages(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	srcURL := "http://127.0.0.1:4566/000000000000/work-q"
	dlqURL := "http://127.0.0.1:4566/000000000000/my-dlq"
	policy := `{"deadLetterTargetArn":"arn:aws:sqs:us-east-1:000000000000:my-dlq","maxReceiveCount":3}`
	if err := store.PutQueue(ctx, "work-q", srcURL, []byte(`{"RedrivePolicy":`+quoteJSON(policy)+`}`)); err != nil {
		t.Fatalf("PutQueue src: %v", err)
	}
	if err := store.PutQueue(ctx, "my-dlq", dlqURL, nil); err != nil {
		t.Fatalf("PutQueue dlq: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: "my-dlq", Body: "hello", MD5Body: "x",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "000000000000")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "StartMessageMoveTask", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"SourceArn": {"arn:aws:sqs:us-east-1:000000000000:my-dlq"},
	})
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "<TaskHandle>") {
		t.Fatalf("missing TaskHandle: %s", rec.Body.String())
	}

	counts, err := store.GetQueueMessageCounts(ctx, "work-q")
	if err != nil {
		t.Fatalf("counts work-q: %v", err)
	}
	if counts.Available != 1 {
		t.Fatalf("work-q available=%d want 1", counts.Available)
	}
	dlqCounts, err := store.GetQueueMessageCounts(ctx, "my-dlq")
	if err != nil {
		t.Fatalf("counts dlq: %v", err)
	}
	if dlqCounts.Available != 0 {
		t.Fatalf("dlq available=%d want 0", dlqCounts.Available)
	}
}

func TestListDeadLetterSourceQueues(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	srcURL := "http://127.0.0.1:4566/000000000000/work-q"
	dlqURL := "http://127.0.0.1:4566/000000000000/my-dlq"
	policy := `{"deadLetterTargetArn":"arn:aws:sqs:us-east-1:000000000000:my-dlq","maxReceiveCount":3}`
	if err := store.PutQueue(ctx, "work-q", srcURL, []byte(`{"RedrivePolicy":`+quoteJSON(policy)+`}`)); err != nil {
		t.Fatalf("PutQueue src: %v", err)
	}
	if err := store.PutQueue(ctx, "my-dlq", dlqURL, nil); err != nil {
		t.Fatalf("PutQueue dlq: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "000000000000")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ListDeadLetterSourceQueues", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {dlqURL}})
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), srcURL) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func quoteJSON(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}
