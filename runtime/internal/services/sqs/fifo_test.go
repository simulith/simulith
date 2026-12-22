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

func TestCreateQueue_fifo_success(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	op := contracts.QueryOperation{Name: "CreateQueue", APIVersion: contracts.SQSAPIVersion}

	values := url.Values{"QueueName": {"orders.fifo"}}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, req, op, values)
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "orders.fifo") {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestSendMessage_fifo_requiresGroupId(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/work.fifo"
	attrs := []byte(`{"FifoQueue":"true"}`)
	if err := store.PutQueue(ctx, "work.fifo", queueURL, attrs); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	op := contracts.QueryOperation{Name: "SendMessage", APIVersion: contracts.SQSAPIVersion}

	values := url.Values{
		"QueueUrl":    {queueURL},
		"MessageBody": {"hello"},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, req, op, values)
	if rec.Code != 400 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "MessageGroupId") {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestSendReceive_fifo_order(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	createOp := contracts.QueryOperation{Name: "CreateQueue", APIVersion: contracts.SQSAPIVersion}
	createRec := httptest.NewRecorder()
	h.ServeOperation(createRec, req, createOp, url.Values{"QueueName": {"seq.fifo"}})
	if createRec.Code != 200 {
		t.Fatalf("create status=%d", createRec.Code)
	}
	queueURL := "http://127.0.0.1:4566/000000000000/seq.fifo"
	sendOp := contracts.QueryOperation{Name: "SendMessage", APIVersion: contracts.SQSAPIVersion}

	for _, body := range []string{"one", "two", "three"} {
		values := url.Values{
			"QueueUrl":               {queueURL},
			"MessageBody":            {body},
			"MessageGroupId":         {"g1"},
			"MessageDeduplicationId": {body},
		}
		rec := httptest.NewRecorder()
		h.ServeOperation(rec, req, sendOp, values)
		if rec.Code != 200 {
			t.Fatalf("send %q status=%d body=%s", body, rec.Code, rec.Body.String())
		}
	}

	recvOp := contracts.QueryOperation{Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion}
	recvValues := url.Values{
		"QueueUrl":                      {queueURL},
		"MaxNumberOfMessages":           {"3"},
		"AttributeName.1":                 {"MessageGroupId"},
		"AttributeName.2":                 {"SequenceNumber"},
	}
	recvRec := httptest.NewRecorder()
	h.ServeOperation(recvRec, req, recvOp, recvValues)
	if recvRec.Code != 200 {
		t.Fatalf("recv status=%d body=%s", recvRec.Code, recvRec.Body.String())
	}
	body := recvRec.Body.String()
	for _, want := range []string{"one", "two", "three"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
	if !strings.Contains(body, "<Name>SequenceNumber</Name>") {
		t.Fatalf("expected sequence numbers in attributes in %s", body)
	}
}

func TestCreateQueue_fifo_throughputAndScope(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	op := contracts.QueryOperation{Name: "CreateQueue", APIVersion: contracts.SQSAPIVersion}

	values := url.Values{
		"QueueName":                    {"high-throughput.fifo"},
		"Attribute.1.Name":             {"FifoQueue"},
		"Attribute.1.Value":            {"true"},
		"Attribute.2.Name":             {"FifoThroughputLimit"},
		"Attribute.2.Value":            {"perMessageGroupId"},
		"Attribute.3.Name":             {"DeduplicationScope"},
		"Attribute.3.Value":            {"messageGroup"},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, req, op, values)
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "high-throughput.fifo") {
		t.Fatalf("body=%s", rec.Body.String())
	}
}
