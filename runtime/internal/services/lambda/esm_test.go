package lambda

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func TestCreateEventSourceMapping_success(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	seedQueue(t, h, "worker-queue")

	createFunctionWithZip(t, h, "worker", "nodejs20.x", "index.handler", makeZipWithJS(t,
		`exports.handler = async (event) => ({ count: (event.Records || []).length });`))

	arn := fmt.Sprintf("arn:aws:sqs:%s:%s:worker-queue", h.Region, h.AccountID)
	body := fmt.Sprintf(`{
		"EventSourceArn": %q,
		"FunctionName": "worker",
		"BatchSize": 5,
		"Enabled": true
	}`, arn)
	rec := doRequest(h, http.MethodPost, "/2015-03-31/event-source-mappings", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var resp esmConfiguration
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.UUID == "" || resp.State != "Enabled" || resp.BatchSize != 5 {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestCreateEventSourceMapping_functionArn(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	seedQueue(t, h, "worker-queue")

	createFunctionWithZip(t, h, "worker", "nodejs20.x", "index.handler", makeZipWithJS(t,
		`exports.handler = async (event) => ({ count: (event.Records || []).length });`))

	queueARN := fmt.Sprintf("arn:aws:sqs:%s:%s:worker-queue", h.Region, h.AccountID)
	functionARN := fmt.Sprintf("arn:aws:lambda:%s:%s:function:worker", h.Region, h.AccountID)
	body := fmt.Sprintf(`{
		"EventSourceArn": %q,
		"FunctionName": %q,
		"BatchSize": 5,
		"Enabled": true
	}`, queueARN, functionARN)
	rec := doRequest(h, http.MethodPost, "/2015-03-31/event-source-mappings", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var resp esmConfiguration
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.FunctionArn != functionARN {
		t.Fatalf("FunctionArn = %q, want %q", resp.FunctionArn, functionARN)
	}
}

func TestCreateEventSourceMapping_queueNotFound(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	createFunctionWithZip(t, h, "fn", "nodejs20.x", "index.handler", makeZip(t))

	body := fmt.Sprintf(`{
		"EventSourceArn": "arn:aws:sqs:%s:%s:missing-queue",
		"FunctionName": "fn"
	}`, h.Region, h.AccountID)
	rec := doRequest(h, http.MethodPost, "/2015-03-31/event-source-mappings", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

func TestListEventSourceMappings_byFunction(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	seedQueue(t, h, "list-queue")
	createFunctionWithZip(t, h, "esm-demo", "nodejs20.x", "index.handler", makeZip(t))

	arn := fmt.Sprintf("arn:aws:sqs:%s:%s:list-queue", h.Region, h.AccountID)
	createBody := fmt.Sprintf(`{"EventSourceArn":%q,"FunctionName":"esm-demo"}`, arn)
	rec := doRequest(h, http.MethodPost, "/2015-03-31/event-source-mappings", createBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body=%s", rec.Code, rec.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/2015-03-31/event-source-mappings?FunctionName=esm-demo", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		EventSourceMappings []esmConfiguration `json:"EventSourceMappings"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&listResp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(listResp.EventSourceMappings) != 1 {
		t.Fatalf("expected 1 mapping, got %d", len(listResp.EventSourceMappings))
	}
	if listResp.EventSourceMappings[0].FunctionArn == "" || listResp.EventSourceMappings[0].UUID == "" {
		t.Fatalf("unexpected mapping: %+v", listResp.EventSourceMappings[0])
	}
}

func TestDeleteEventSourceMapping_success(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	seedQueue(t, h, "q-del")
	createFunctionWithZip(t, h, "fn", "nodejs20.x", "index.handler", makeZip(t))

	arn := fmt.Sprintf("arn:aws:sqs:%s:%s:q-del", h.Region, h.AccountID)
	createBody := fmt.Sprintf(`{"EventSourceArn":%q,"FunctionName":"fn"}`, arn)
	rec := doRequest(h, http.MethodPost, "/2015-03-31/event-source-mappings", createBody)
	var created esmConfiguration
	_ = json.NewDecoder(rec.Body).Decode(&created)

	rec = doRequest(h, http.MethodDelete, "/2015-03-31/event-source-mappings/"+created.UUID, "")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("delete status = %d, body=%s", rec.Code, rec.Body.String())
	}
}

func TestESMPoller_invokesOnMessage(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)
	seedQueue(t, h, "poll-queue")

	js := `exports.handler = async (event) => ({ records: event.Records.length });`
	createFunctionWithZip(t, h, "poller-fn", "nodejs20.x", "index.handler", makeZipWithJS(t, js))

	arn := fmt.Sprintf("arn:aws:sqs:%s:%s:poll-queue", h.Region, h.AccountID)
	createBody := fmt.Sprintf(`{"EventSourceArn":%q,"FunctionName":"poller-fn","BatchSize":10}`, arn)
	rec := doRequest(h, http.MethodPost, "/2015-03-31/event-source-mappings", createBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create esm: %d %s", rec.Code, rec.Body.String())
	}

	sqsStore := h.SQS.(state.SQSStore)
	_ = sqsStore.PutMessage(context.Background(), state.StoredMessage{
		MessageID:     "m1",
		QueueName:     "poll-queue",
		Body:          "hello",
		MD5Body:       "abc",
		ReceiptHandle: "rh1",
		ReceiveCount:  1,
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
	})

	p := &ESMPoller{handler: h, sqs: sqsStore, logger: nil}
	p.pollOnce(context.Background())

	msgs, err := sqsStore.ReceiveMessages(context.Background(), "poll-queue", 10, 0, false)
	if err != nil {
		t.Fatalf("receive: %v", err)
	}
	if len(msgs) != 0 {
		t.Fatalf("expected message deleted after invoke, still have %d", len(msgs))
	}
}

func TestESMPoller_disabledDoesNotConsume(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	seedQueue(t, h, "idle-queue")
	createFunctionWithZip(t, h, "idle-fn", "nodejs20.x", "index.handler", makeZip(t))

	arn := fmt.Sprintf("arn:aws:sqs:%s:%s:idle-queue", h.Region, h.AccountID)
	createBody := fmt.Sprintf(`{"EventSourceArn":%q,"FunctionName":"idle-fn","BatchSize":10,"Enabled":false}`, arn)
	rec := doRequest(h, http.MethodPost, "/2015-03-31/event-source-mappings", createBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create esm: %d %s", rec.Code, rec.Body.String())
	}
	var created esmConfiguration
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.State != "Disabled" {
		t.Fatalf("state = %q, want Disabled", created.State)
	}

	sqsStore := h.SQS.(state.SQSStore)
	if err := sqsStore.PutMessage(context.Background(), state.StoredMessage{
		MessageID:     "m-idle",
		QueueName:     "idle-queue",
		Body:          "stay",
		MD5Body:       "abc",
		ReceiptHandle: "rh-idle",
		ReceiveCount:  0,
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("put message: %v", err)
	}

	p := &ESMPoller{handler: h, sqs: sqsStore, logger: nil}
	p.pollOnce(context.Background())

	msgs, err := sqsStore.ReceiveMessages(context.Background(), "idle-queue", 10, 0, false)
	if err != nil {
		t.Fatalf("receive: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Body != "stay" {
		t.Fatalf("disabled ESM consumed the queue: %+v", msgs)
	}
}

func seedQueue(t *testing.T, h *Handler, name string) {
	t.Helper()
	if h.SQS == nil {
		t.Fatal("SQS store required")
	}
	url := fmt.Sprintf("http://127.0.0.1:4566/000000000000/%s", name)
	if err := h.SQS.PutQueue(context.Background(), name, url, []byte(`{}`)); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
}
