package sqs_test

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/services/sqs"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestCreateQueue_success(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", strings.NewReader(""))
	rec := httptest.NewRecorder()

	values := url.Values{}
	values.Set("Action", "CreateQueue")
	values.Set("QueueName", "my-queue")

	h.ServeOperation(rec, req, contracts.QueryOperation{
		Name:           "CreateQueue",
		EndpointPrefix: "sqs",
		APIVersion:     contracts.SQSAPIVersion,
	}, values)

	if rec.Code != 200 {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<QueueUrl>http://127.0.0.1:4566/000000000000/my-queue</QueueUrl>") {
		t.Fatalf("body = %s", body)
	}
}

func TestCreateQueue_idempotentDuplicate(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	values := url.Values{"QueueName": {"dup-queue"}}

	rec1 := httptest.NewRecorder()
	h.ServeOperation(rec1, req, contracts.QueryOperation{Name: "CreateQueue", APIVersion: contracts.SQSAPIVersion}, values)
	if rec1.Code != 200 {
		t.Fatalf("first create: %d", rec1.Code)
	}
	url1 := extractXMLTag(rec1.Body.String(), "QueueUrl")

	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, req, contracts.QueryOperation{Name: "CreateQueue", APIVersion: contracts.SQSAPIVersion}, values)
	if rec2.Code != 200 {
		t.Fatalf("expected idempotent 200, got %d body=%s", rec2.Code, rec2.Body.String())
	}
	url2 := extractXMLTag(rec2.Body.String(), "QueueUrl")
	if url1 != url2 || url1 == "" {
		t.Fatalf("urls: first=%q second=%q", url1, url2)
	}
}

func TestCreateQueue_duplicateMismatchedAttributes(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	with60 := url.Values{"QueueName": {"attr-dup-queue"}, "Attribute.1.Name": {"VisibilityTimeout"}, "Attribute.1.Value": {"60"}}

	rec1 := httptest.NewRecorder()
	h.ServeOperation(rec1, req, contracts.QueryOperation{Name: "CreateQueue", APIVersion: contracts.SQSAPIVersion}, with60)
	if rec1.Code != 200 {
		t.Fatalf("first create: %d", rec1.Code)
	}

	with90 := url.Values{"QueueName": {"attr-dup-queue"}, "Attribute.1.Name": {"VisibilityTimeout"}, "Attribute.1.Value": {"90"}}
	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, req, contracts.QueryOperation{Name: "CreateQueue", APIVersion: contracts.SQSAPIVersion}, with90)
	if rec2.Code != 400 || !strings.Contains(rec2.Body.String(), "QueueAlreadyExists") {
		t.Fatalf("status=%d body=%s", rec2.Code, rec2.Body.String())
	}

	rec3 := httptest.NewRecorder()
	h.ServeOperation(rec3, req, contracts.QueryOperation{Name: "CreateQueue", APIVersion: contracts.SQSAPIVersion}, with60)
	if rec3.Code != 200 {
		t.Fatalf("matching recreate: %d", rec3.Code)
	}
}

func TestCreateQueue_idempotentReturnsStoredURL(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	values := url.Values{"QueueName": {"stored-url-queue"}}
	req1 := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	rec1 := httptest.NewRecorder()
	h.ServeOperation(rec1, req1, contracts.QueryOperation{Name: "CreateQueue", APIVersion: contracts.SQSAPIVersion}, values)
	storedURL := extractXMLTag(rec1.Body.String(), "QueueUrl")

	req2 := httptest.NewRequest("POST", "http://other-host:9999/", nil)
	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, req2, contracts.QueryOperation{Name: "CreateQueue", APIVersion: contracts.SQSAPIVersion}, values)
	if rec2.Code != 200 {
		t.Fatalf("status=%d", rec2.Code)
	}
	if got := extractXMLTag(rec2.Body.String(), "QueueUrl"); got != storedURL {
		t.Fatalf("got %q want stored %q", got, storedURL)
	}
}

func extractXMLTag(body, tag string) string {
	start := strings.Index(body, "<"+tag+">")
	if start < 0 {
		return ""
	}
	start += len(tag) + 2
	end := strings.Index(body[start:], "</"+tag+">")
	if end < 0 {
		return ""
	}
	return body[start : start+end]
}

func TestCreateQueue_invalidName(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	op := contracts.QueryOperation{Name: "CreateQueue", APIVersion: contracts.SQSAPIVersion}

	cases := []struct {
		name      string
		queueName string
	}{
		{name: "empty", queueName: ""},
		{name: "invalid_chars", queueName: "bad queue"},
		{name: "invalid_fifo_chars", queueName: "bad queue.fifo"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			values := url.Values{"QueueName": {tc.queueName}}
			rec := httptest.NewRecorder()
			h.ServeOperation(rec, req, op, values)
			if rec.Code != 400 {
				t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), "InvalidParameterValue") {
				t.Fatalf("body = %s", rec.Body.String())
			}
		})
	}
}

func TestValidateQueueName_acceptsFifo(t *testing.T) {
	t.Parallel()
	if err := sqs.ValidateQueueName("orders.fifo"); err != nil {
		t.Fatalf("expected fifo acceptance: %v", err)
	}
}

func TestSendMessage_success(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/msg-queue"
	if err := store.PutQueue(ctx, "msg-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	values := url.Values{}
	values.Set("QueueUrl", queueURL)
	values.Set("MessageBody", "hello")

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, req, contracts.QueryOperation{
		Name:       "SendMessage",
		APIVersion: contracts.SQSAPIVersion,
	}, values)

	if rec.Code != 200 {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "SendMessageResponse") {
		t.Fatalf("body = %s", body)
	}
	if !strings.Contains(body, "<MD5OfMessageBody>5d41402abc4b2a76b9719d911017c592</MD5OfMessageBody>") {
		t.Fatalf("body = %s", body)
	}
}

func TestSendMessage_queueNotFound(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	values := url.Values{
		"QueueUrl":    {"http://127.0.0.1:4566/000000000000/missing"},
		"MessageBody": {"hello"},
	}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, req, contracts.QueryOperation{Name: "SendMessage", APIVersion: contracts.SQSAPIVersion}, values)
	if rec.Code != 400 {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "NonExistentQueue") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestSendMessage_invalidInput(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/msg-queue"
	if err := store.PutQueue(ctx, "msg-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	op := contracts.QueryOperation{Name: "SendMessage", APIVersion: contracts.SQSAPIVersion}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, req, op, url.Values{"QueueUrl": {queueURL}})
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "InvalidParameterValue") {
		t.Fatalf("missing body: status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeOperation(rec, req, op, url.Values{"MessageBody": {"hello"}})
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "InvalidParameterValue") {
		t.Fatalf("missing url: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestReceiveMessage_success(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/recv-queue"
	if err := store.PutQueue(ctx, "recv-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: "recv-queue", Body: "payload", MD5Body: "abc",
		VisibleAfter: "2000-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	values := url.Values{"QueueUrl": {queueURL}}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, req, contracts.QueryOperation{
		Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion,
	}, values)

	if rec.Code != 200 {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "ReceiveMessageResponse") {
		t.Fatalf("body = %s", body)
	}
	if !strings.Contains(body, "<Body>payload</Body>") {
		t.Fatalf("body = %s", body)
	}
	handle := extractReceiptHandle(body)
	if handle == "" || strings.HasPrefix(handle, "simulith:") {
		t.Fatalf("expected opaque receipt handle, got %q body=%s", handle, body)
	}
	if len(handle) < 80 {
		t.Fatalf("handle too short: %q", handle)
	}
}

func TestReceiveMessage_longPollTimeout(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/long-poll-empty"
	if err := store.PutQueue(ctx, "long-poll-empty", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	start := time.Now()
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}, "WaitTimeSeconds": {"1"}})

	elapsed := time.Since(start)
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "<Message>") {
		t.Fatalf("expected empty result, body=%s", rec.Body.String())
	}
	if elapsed < 800*time.Millisecond {
		t.Fatalf("expected long poll wait, elapsed=%v", elapsed)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("poll took too long, elapsed=%v", elapsed)
	}
}

func TestReceiveMessage_longPollMessageDuringWait(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/long-poll-msg"
	if err := store.PutQueue(ctx, "long-poll-msg", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	// visible_after uses second-granularity RFC3339 in ReceiveMessages
	visibleAfter := time.Now().UTC().Add(3 * time.Second).Format(time.RFC3339)
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "delayed-msg", QueueName: "long-poll-msg", Body: "arrived", MD5Body: "x",
		VisibleAfter: visibleAfter,
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	start := time.Now()
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}, "WaitTimeSeconds": {"5"}})

	elapsed := time.Since(start)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "arrived") {
		t.Fatalf("status=%d body=%s elapsed=%v", rec.Code, rec.Body.String(), elapsed)
	}
	if elapsed < 2*time.Second {
		t.Fatalf("expected wait until message visible, elapsed=%v", elapsed)
	}
	if elapsed > 6*time.Second {
		t.Fatalf("expected return before full wait timeout, elapsed=%v", elapsed)
	}
}

func TestReceiveMessage_queueDefaultWait(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/queue-wait-default"
	attrs := []byte(`{"ReceiveMessageWaitTimeSeconds":"1"}`)
	if err := store.PutQueue(ctx, "queue-wait-default", queueURL, attrs); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	start := time.Now()
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}})

	if rec.Code != 200 || strings.Contains(rec.Body.String(), "<Message>") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if time.Since(start) < 800*time.Millisecond {
		t.Fatalf("expected queue default wait, elapsed=%v", time.Since(start))
	}
}

func TestReceiveMessage_invalidWaitTimeSeconds(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/bad-wait"
	if err := store.PutQueue(ctx, "bad-wait", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}, "WaitTimeSeconds": {"25"}})

	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "InvalidParameterValue") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestReceiveMessage_empty(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/empty-queue"
	if err := store.PutQueue(ctx, "empty-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}})

	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "<Message>") {
		t.Fatalf("expected empty result, body=%s", rec.Body.String())
	}
}

func TestReceiveMessage_queueNotFound(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"QueueUrl": {"http://127.0.0.1:4566/000000000000/missing"},
	})
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "NonExistentQueue") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func extractReceiptHandle(body string) string {
	const open = "<ReceiptHandle>"
	const close = "</ReceiptHandle>"
	start := strings.Index(body, open)
	if start < 0 {
		return ""
	}
	start += len(open)
	end := strings.Index(body[start:], close)
	if end < 0 {
		return ""
	}
	return body[start : start+end]
}

func TestDeleteMessage_success(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/del-queue"
	if err := store.PutQueue(ctx, "del-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: "del-queue", Body: "payload", MD5Body: "abc",
		VisibleAfter: "2000-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)

	recvRec := httptest.NewRecorder()
	h.ServeOperation(recvRec, req, contracts.QueryOperation{
		Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}})
	handle := extractReceiptHandle(recvRec.Body.String())
	if handle == "" {
		t.Fatalf("missing handle: %s", recvRec.Body.String())
	}

	delRec := httptest.NewRecorder()
	h.ServeOperation(delRec, req, contracts.QueryOperation{
		Name: "DeleteMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}, "ReceiptHandle": {handle}})
	if delRec.Code != 200 {
		t.Fatalf("delete status = %d body=%s", delRec.Code, delRec.Body.String())
	}
	if !strings.Contains(delRec.Body.String(), "DeleteMessageResponse") {
		t.Fatalf("body = %s", delRec.Body.String())
	}
	if _, err := store.GetMessage(ctx, "m1"); !errors.Is(err, state.ErrMessageNotFound) {
		t.Fatalf("expected message deleted, err=%v", err)
	}

	emptyRec := httptest.NewRecorder()
	h.ServeOperation(emptyRec, req, contracts.QueryOperation{
		Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}})
	if emptyRec.Code != 200 || strings.Contains(emptyRec.Body.String(), "<Message>") {
		t.Fatalf("expected empty receive, body=%s", emptyRec.Body.String())
	}
}

func TestDeleteMessage_staleHandle(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/stale-queue"
	if err := store.PutQueue(ctx, "stale-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: "stale-queue", Body: "payload", MD5Body: "abc",
		VisibleAfter: "2000-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	opRecv := contracts.QueryOperation{Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion}
	recvValues := url.Values{"QueueUrl": {queueURL}, "VisibilityTimeout": {"0"}}

	recv1 := httptest.NewRecorder()
	h.ServeOperation(recv1, req, opRecv, recvValues)
	staleHandle := extractReceiptHandle(recv1.Body.String())
	if staleHandle == "" {
		t.Fatalf("missing handle: %s", recv1.Body.String())
	}

	recv2 := httptest.NewRecorder()
	h.ServeOperation(recv2, req, opRecv, recvValues)
	currentHandle := extractReceiptHandle(recv2.Body.String())
	if currentHandle == "" || currentHandle == staleHandle {
		t.Fatalf("expected new handle, stale=%q current=%q", staleHandle, currentHandle)
	}

	delStale := httptest.NewRecorder()
	h.ServeOperation(delStale, req, contracts.QueryOperation{
		Name: "DeleteMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}, "ReceiptHandle": {staleHandle}})
	if delStale.Code != 200 {
		t.Fatalf("stale delete status = %d body=%s", delStale.Code, delStale.Body.String())
	}
	if _, err := store.GetMessage(ctx, "m1"); err != nil {
		if errors.Is(err, state.ErrMessageNotFound) {
			t.Fatal("message should remain after stale handle delete")
		}
		t.Fatalf("GetMessage: %v", err)
	}

	delCurrent := httptest.NewRecorder()
	h.ServeOperation(delCurrent, req, contracts.QueryOperation{
		Name: "DeleteMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}, "ReceiptHandle": {currentHandle}})
	if delCurrent.Code != 200 {
		t.Fatalf("current delete status = %d", delCurrent.Code)
	}
	if _, err := store.GetMessage(ctx, "m1"); !errors.Is(err, state.ErrMessageNotFound) {
		t.Fatalf("expected message deleted, err=%v", err)
	}
}

func TestDeleteMessage_invalidHandle(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/del-queue"
	if err := store.PutQueue(ctx, "del-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "DeleteMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"QueueUrl":      {queueURL},
		"ReceiptHandle": {"not-a-valid-handle"},
	})
	if rec.Code != 404 {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "ReceiptHandleIsInvalid") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestDeleteMessage_queueNotFound(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "DeleteMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"QueueUrl":      {"http://127.0.0.1:4566/000000000000/missing"},
		"ReceiptHandle": {"simulith:missing:1:abcd1234"},
	})
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "NonExistentQueue") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestDeleteMessage_invalidInput(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/del-queue"
	if err := store.PutQueue(ctx, "del-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "/", nil)
	op := contracts.QueryOperation{Name: "DeleteMessage", APIVersion: contracts.SQSAPIVersion}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, req, op, url.Values{"ReceiptHandle": {"simulith:x:1:y"}})
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "InvalidParameterValue") {
		t.Fatalf("missing url: status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeOperation(rec, req, op, url.Values{"QueueUrl": {queueURL}})
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "InvalidParameterValue") {
		t.Fatalf("missing handle: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeleteMessage_inFlight(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/inflight-queue"
	if err := store.PutQueue(ctx, "inflight-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: "inflight-queue", Body: "payload", MD5Body: "abc",
		VisibleAfter: "2000-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)

	recvRec := httptest.NewRecorder()
	h.ServeOperation(recvRec, req, contracts.QueryOperation{
		Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}, "VisibilityTimeout": {"3600"}})
	handle := extractReceiptHandle(recvRec.Body.String())

	delRec := httptest.NewRecorder()
	h.ServeOperation(delRec, req, contracts.QueryOperation{
		Name: "DeleteMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}, "ReceiptHandle": {handle}})
	if delRec.Code != 200 {
		t.Fatalf("delete in-flight status = %d body=%s", delRec.Code, delRec.Body.String())
	}
	if _, err := store.GetMessage(ctx, "m1"); !errors.Is(err, state.ErrMessageNotFound) {
		t.Fatalf("expected message deleted while in-flight, err=%v", err)
	}
}

func TestGetQueueAttributes_success(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/attr-queue"
	if err := store.PutQueue(ctx, "attr-queue", queueURL, []byte(`{"VisibilityTimeout":"45"}`)); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: "attr-queue", Body: "hi", MD5Body: "x",
		VisibleAfter: "2000-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "000000000000")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, req, contracts.QueryOperation{
		Name: "GetQueueAttributes", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"QueueUrl":        {queueURL},
		"AttributeName.1": {"QueueArn"},
		"AttributeName.2": {"VisibilityTimeout"},
		"AttributeName.3": {"ApproximateNumberOfMessages"},
	}) {
		t.Fatal("GetQueueAttributes not handled")
	}

	if rec.Code != 200 {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<Name>QueueArn</Name>") {
		t.Fatalf("body = %s", body)
	}
	if !strings.Contains(body, "arn:aws:sqs:us-east-1:000000000000:attr-queue") {
		t.Fatalf("body = %s", body)
	}
	if !strings.Contains(body, "<Name>VisibilityTimeout</Name>") || !strings.Contains(body, "<Value>45</Value>") {
		t.Fatalf("body = %s", body)
	}
	if !strings.Contains(body, "<Name>ApproximateNumberOfMessages</Name>") || !strings.Contains(body, "<Value>1</Value>") {
		t.Fatalf("body = %s", body)
	}
}

func TestGetQueueUrl_success(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/url-queue"
	if err := store.PutQueue(ctx, "url-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "000000000000")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, req, contracts.QueryOperation{
		Name: "GetQueueUrl", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueName": {"url-queue"}}) {
		t.Fatal("GetQueueUrl not handled")
	}

	if rec.Code != 200 {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "<QueueUrl>"+queueURL+"</QueueUrl>") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestGetQueueUrl_demoQueueSeedURL(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	seedURL := "http://127.0.0.1:4566/000000000000/demo-queue"
	if err := store.PutQueue(t.Context(), "demo-queue", seedURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "000000000000")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "GetQueueUrl", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueName": {"demo-queue"}})

	if rec.Code != 200 || !strings.Contains(rec.Body.String(), seedURL) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestGetQueueUrl_queueNotFound(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "GetQueueUrl", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueName": {"missing-queue"}})

	if rec.Code != 400 {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "NonExistentQueue") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestGetQueueUrl_invalidName(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "GetQueueUrl", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueName": {"bad queue"}})

	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "InvalidParameterValue") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestGetQueueUrl_crossAccountRejected(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	if err := store.PutQueue(ctx, "acct-queue", "http://127.0.0.1:4566/000000000000/acct-queue", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "000000000000")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "GetQueueUrl", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"QueueName":               {"acct-queue"},
		"QueueOwnerAWSAccountId": {"999999999999"},
	})

	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "InvalidParameterValue") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestListQueues_empty(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ListQueues", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{}) {
		t.Fatal("ListQueues not handled")
	}
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<ListQueuesResult>") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "<QueueUrl>") {
		t.Fatalf("expected no queues, body=%s", rec.Body.String())
	}
}

func TestListQueues_prefixAndPagination(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	seedURL := "http://127.0.0.1:4566/000000000000/demo-queue"
	for _, q := range []struct{ name, url string }{
		{"alpha", "http://127.0.0.1:4566/000000000000/alpha"},
		{"beta", "http://127.0.0.1:4566/000000000000/beta"},
		{"demo-queue", seedURL},
	} {
		if err := store.PutQueue(ctx, q.name, q.url, nil); err != nil {
			t.Fatalf("PutQueue %s: %v", q.name, err)
		}
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ListQueues", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueNamePrefix": {"demo"}})

	if rec.Code != 200 || !strings.Contains(rec.Body.String(), seedURL) {
		t.Fatalf("prefix status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Count(rec.Body.String(), "<QueueUrl>") != 1 {
		t.Fatalf("prefix body=%s", rec.Body.String())
	}

	page1 := httptest.NewRecorder()
	h.ServeOperation(page1, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ListQueues", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"MaxResults": {"2"}})
	if page1.Code != 200 || strings.Count(page1.Body.String(), "<QueueUrl>") != 2 {
		t.Fatalf("page1 body=%s", page1.Body.String())
	}
	if !strings.Contains(page1.Body.String(), "<NextToken>2</NextToken>") {
		t.Fatalf("page1 missing token: %s", page1.Body.String())
	}

	page2 := httptest.NewRecorder()
	h.ServeOperation(page2, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ListQueues", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"MaxResults": {"2"}, "NextToken": {"2"}})
	if page2.Code != 200 || strings.Count(page2.Body.String(), "<QueueUrl>") != 1 {
		t.Fatalf("page2 body=%s", page2.Body.String())
	}
	if strings.Contains(page2.Body.String(), "<NextToken>") {
		t.Fatalf("page2 should not have NextToken: %s", page2.Body.String())
	}
}

func TestListQueues_invalidMaxResults(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ListQueues", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"MaxResults": {"0"}})

	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "InvalidParameterValue") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeleteQueue_successWithMessages(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/teardown-q"
	if err := store.PutQueue(ctx, "teardown-q", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: "teardown-q", Body: "x", MD5Body: "y",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "DeleteQueue", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}}) {
		t.Fatal("DeleteQueue not handled")
	}
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "DeleteQueueResponse") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	queue, err := store.GetQueue(ctx, "teardown-q")
	if err != nil {
		t.Fatalf("GetQueue after delete = %v", err)
	}
	if !queue.IsDeleting() {
		t.Fatalf("expected deleting tombstone, got DeletedAt=%q", queue.DeletedAt)
	}

	listRec := httptest.NewRecorder()
	h.ServeOperation(listRec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ListQueues", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{})
	if strings.Contains(listRec.Body.String(), queueURL) {
		t.Fatalf("list still has url: %s", listRec.Body.String())
	}
}

func TestDeleteQueue_getQueueAttributesStillWorksDuringTombstone(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/gqa-del-q"
	if err := store.PutQueue(ctx, "gqa-del-q", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	delRec := httptest.NewRecorder()
	if !h.ServeOperation(delRec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "DeleteQueue", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}}) {
		t.Fatal("DeleteQueue not handled")
	}
	if delRec.Code != 200 {
		t.Fatalf("DeleteQueue status=%d body=%s", delRec.Code, delRec.Body.String())
	}

	gqaRec := httptest.NewRecorder()
	if !h.ServeOperation(gqaRec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "GetQueueAttributes", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}}) {
		t.Fatal("GetQueueAttributes not handled")
	}
	if gqaRec.Code != 200 || !strings.Contains(gqaRec.Body.String(), "GetQueueAttributesResult") {
		t.Fatalf("GetQueueAttributes status=%d body=%s", gqaRec.Code, gqaRec.Body.String())
	}
}

func TestDeleteQueue_sendMessageRejectedDuringTombstone(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/send-del-q"
	if err := store.PutQueue(ctx, "send-del-q", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	delRec := httptest.NewRecorder()
	h.ServeOperation(delRec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "DeleteQueue", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}})

	sendRec := httptest.NewRecorder()
	h.ServeOperation(sendRec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "SendMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}, "MessageBody": {"hello"}})

	if sendRec.Code != 400 || !strings.Contains(sendRec.Body.String(), "NonExistentQueue") {
		t.Fatalf("SendMessage status=%d body=%s", sendRec.Code, sendRec.Body.String())
	}
}

func TestDeleteQueue_queueNotFound(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "DeleteQueue", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {"http://127.0.0.1:4566/000000000000/missing-q"}})

	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "NonExistentQueue") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeleteQueue_invalidQueueUrl(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "DeleteQueue", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {"not-a-url"}})

	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "InvalidParameterValue") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestSetQueueAttributes_success(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/set-attr-q"
	if err := store.PutQueue(ctx, "set-attr-q", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "SetQueueAttributes", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"QueueUrl":           {queueURL},
		"Attribute.1.Name":   {"VisibilityTimeout"},
		"Attribute.1.Value":  {"90"},
	}) {
		t.Fatal("SetQueueAttributes not handled")
	}
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "SetQueueAttributesResponse") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	getRec := httptest.NewRecorder()
	h.ServeOperation(getRec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "GetQueueAttributes", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"QueueUrl":            {queueURL},
		"AttributeName.1":     {"VisibilityTimeout"},
	})
	if !strings.Contains(getRec.Body.String(), "<Value>90</Value>") {
		t.Fatalf("get body=%s", getRec.Body.String())
	}
}

func TestSetQueueAttributes_redrivePolicy(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/src-q"
	policy := `{"deadLetterTargetArn":"arn:aws:sqs:us-east-1:000000000000:my-dlq","maxReceiveCount":5}`
	if err := store.PutQueue(ctx, "src-q", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "000000000000")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "SetQueueAttributes", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"QueueUrl":          {queueURL},
		"Attribute.1.Name":  {"RedrivePolicy"},
		"Attribute.1.Value": {policy},
	})
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	getRec := httptest.NewRecorder()
	h.ServeOperation(getRec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "GetQueueAttributes", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"QueueUrl":        {queueURL},
		"AttributeName.1": {"RedrivePolicy"},
	})
	body := getRec.Body.String()
	if !strings.Contains(body, "RedrivePolicy") || !strings.Contains(body, "deadLetterTargetArn") ||
		!strings.Contains(body, "my-dlq") || !strings.Contains(body, "maxReceiveCount") {
		t.Fatalf("get body=%s", body)
	}
}

func TestSetQueueAttributes_queueNotFound(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "SetQueueAttributes", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"QueueUrl":          {"http://127.0.0.1:4566/000000000000/missing"},
		"Attribute.1.Name":  {"VisibilityTimeout"},
		"Attribute.1.Value": {"30"},
	})
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "NonExistentQueue") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestSetQueueAttributes_invalidAttribute(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/bad-attr"
	if err := store.PutQueue(ctx, "bad-attr", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "SetQueueAttributes", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"QueueUrl":          {queueURL},
		"Attribute.1.Name":  {"QueueArn"},
		"Attribute.1.Value": {"arn:aws:sqs:us-east-1:000000000000:other"},
	})
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "InvalidAttributeValue") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestSetQueueAttributes_postelAttributes(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/postel-attr-queue"
	if err := store.PutQueue(ctx, "postel-attr-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "000000000000")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "SetQueueAttributes", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"QueueUrl":          {queueURL},
		"Attribute.1.Name":  {"SqsManagedSseEnabled"},
		"Attribute.1.Value": {"true"},
		"Attribute.2.Name":  {"Policy"},
		"Attribute.2.Value": {`{"Version":"2012-10-17"}`},
		"Attribute.3.Name":  {"KmsMasterKeyId"},
		"Attribute.3.Value": {"alias/aws/sqs"},
	})
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Verify attributes are retrievable
	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "GetQueueAttributes", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"QueueUrl":        {queueURL},
		"AttributeName.1": {"SqsManagedSseEnabled"},
		"AttributeName.2": {"Policy"},
		"AttributeName.3": {"KmsMasterKeyId"},
	})
	if rec2.Code != 200 {
		t.Fatalf("get status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	body := rec2.Body.String()
	if !strings.Contains(body, "<Name>SqsManagedSseEnabled</Name>") || !strings.Contains(body, "<Value>true</Value>") {
		t.Fatalf("expected SqsManagedSseEnabled, got body=%s", body)
	}
	if !strings.Contains(body, "<Name>KmsMasterKeyId</Name>") || !strings.Contains(body, "<Value>alias/aws/sqs</Value>") {
		t.Fatalf("expected KmsMasterKeyId, got body=%s", body)
	}
}

func TestGetQueueAttributes_queueNotFound(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, req, contracts.QueryOperation{
		Name: "GetQueueAttributes", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {"http://127.0.0.1:4566/000000000000/missing"}})

	if rec.Code != 400 {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "NonExistentQueue") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestSendMessageBatch_mixedSuccessFailure(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/batch-send-q"
	if err := store.PutQueue(ctx, "batch-send-q", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	values := url.Values{"QueueUrl": {queueURL}}
	values.Set("SendMessageBatchRequestEntry.1.Id", "ok")
	values.Set("SendMessageBatchRequestEntry.1.MessageBody", "hello")
	values.Set("SendMessageBatchRequestEntry.2.Id", "bad")
	values.Set("SendMessageBatchRequestEntry.2.MessageBody", "")

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, req, contracts.QueryOperation{
		Name: "SendMessageBatch", APIVersion: contracts.SQSAPIVersion,
	}, values)

	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<SendMessageBatchResultEntry>") || !strings.Contains(body, "<BatchResultErrorEntry>") {
		t.Fatalf("body=%s", body)
	}
	if !strings.Contains(body, "<Id>ok</Id>") || !strings.Contains(body, "<Id>bad</Id>") {
		t.Fatalf("body=%s", body)
	}
}

func TestSendMessageBatch_queueNotFound(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	values := url.Values{
		"QueueUrl": {"http://127.0.0.1:4566/000000000000/missing"},
	}
	values.Set("SendMessageBatchRequestEntry.1.Id", "a")
	values.Set("SendMessageBatchRequestEntry.1.MessageBody", "x")

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, req, contracts.QueryOperation{
		Name: "SendMessageBatch", APIVersion: contracts.SQSAPIVersion,
	}, values)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "NonExistentQueue") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeleteMessageBatch_staleAndInvalid(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/batch-del-q"
	if err := store.PutQueue(ctx, "batch-del-q", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m-batch", QueueName: "batch-del-q", Body: "payload", MD5Body: "abc",
		VisibleAfter: "2000-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	opRecv := contracts.QueryOperation{Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion}
	recvValues := url.Values{"QueueUrl": {queueURL}, "VisibilityTimeout": {"0"}}

	recv1 := httptest.NewRecorder()
	h.ServeOperation(recv1, req, opRecv, recvValues)
	staleHandle := extractReceiptHandle(recv1.Body.String())

	recv2 := httptest.NewRecorder()
	h.ServeOperation(recv2, req, opRecv, recvValues)
	currentHandle := extractReceiptHandle(recv2.Body.String())

	values := url.Values{"QueueUrl": {queueURL}}
	values.Set("DeleteMessageBatchRequestEntry.1.Id", "stale")
	values.Set("DeleteMessageBatchRequestEntry.1.ReceiptHandle", staleHandle)
	values.Set("DeleteMessageBatchRequestEntry.2.Id", "bad")
	values.Set("DeleteMessageBatchRequestEntry.2.ReceiptHandle", "not-valid")
	values.Set("DeleteMessageBatchRequestEntry.3.Id", "good")
	values.Set("DeleteMessageBatchRequestEntry.3.ReceiptHandle", currentHandle)

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, req, contracts.QueryOperation{
		Name: "DeleteMessageBatch", APIVersion: contracts.SQSAPIVersion,
	}, values)
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Count(body, "<DeleteMessageBatchResultEntry>") != 2 {
		t.Fatalf("expected 2 successes (stale+good), body=%s", body)
	}
	if !strings.Contains(body, "ReceiptHandleIsInvalid") {
		t.Fatalf("expected invalid entry failure, body=%s", body)
	}
	if _, err := store.GetMessage(ctx, "m-batch"); !errors.Is(err, state.ErrMessageNotFound) {
		t.Fatalf("message should be deleted, err=%v", err)
	}
}

func TestPurgeQueue_success(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/purge-handler-q"
	if err := store.PutQueue(ctx, "purge-handler-q", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: "purge-handler-q", Body: "x", MD5Body: "md5",
		VisibleAfter: time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "PurgeQueue", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "PurgeQueueResponse") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	counts, err := store.GetQueueMessageCounts(ctx, "purge-handler-q")
	if err != nil {
		t.Fatalf("counts: %v", err)
	}
	if counts.Available != 0 {
		t.Fatalf("expected 0 messages, got %+v", counts)
	}
}

func TestPurgeQueue_throttle(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/purge-throttle-q"
	if err := store.PutQueue(ctx, "purge-throttle-q", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	op := contracts.QueryOperation{Name: "PurgeQueue", APIVersion: contracts.SQSAPIVersion}
	values := url.Values{"QueueUrl": {queueURL}}

	rec1 := httptest.NewRecorder()
	h.ServeOperation(rec1, httptest.NewRequest("POST", "/", nil), op, values)
	if rec1.Code != 200 {
		t.Fatalf("first purge: %d", rec1.Code)
	}

	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, httptest.NewRequest("POST", "/", nil), op, values)
	if rec2.Code != 400 || !strings.Contains(rec2.Body.String(), "PurgeQueueInProgress") {
		t.Fatalf("second purge: status=%d body=%s", rec2.Code, rec2.Body.String())
	}
}

func TestPurgeQueue_queueNotFound(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "PurgeQueue", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {"http://127.0.0.1:4566/000000000000/missing"}})
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "NonExistentQueue") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestChangeMessageVisibility_success(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/vis-queue"
	if err := store.PutQueue(ctx, "vis-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: "vis-queue", Body: "payload", MD5Body: "abc",
		VisibleAfter: "2000-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	opRecv := contracts.QueryOperation{Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion}

	recvRec := httptest.NewRecorder()
	h.ServeOperation(recvRec, req, opRecv, url.Values{
		"QueueUrl": {queueURL}, "VisibilityTimeout": {"3600"},
	})
	handle := extractReceiptHandle(recvRec.Body.String())
	if handle == "" {
		t.Fatalf("missing handle: %s", recvRec.Body.String())
	}

	emptyRec := httptest.NewRecorder()
	h.ServeOperation(emptyRec, req, opRecv, url.Values{"QueueUrl": {queueURL}})
	if strings.Contains(emptyRec.Body.String(), "<Message>") {
		t.Fatalf("expected empty receive while hidden, body=%s", emptyRec.Body.String())
	}

	chgRec := httptest.NewRecorder()
	h.ServeOperation(chgRec, req, contracts.QueryOperation{
		Name: "ChangeMessageVisibility", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}, "ReceiptHandle": {handle}, "VisibilityTimeout": {"0"}})
	if chgRec.Code != 200 || !strings.Contains(chgRec.Body.String(), "ChangeMessageVisibilityResponse") {
		t.Fatalf("change status=%d body=%s", chgRec.Code, chgRec.Body.String())
	}

	againRec := httptest.NewRecorder()
	h.ServeOperation(againRec, req, opRecv, url.Values{"QueueUrl": {queueURL}})
	if !strings.Contains(againRec.Body.String(), "<Message>") {
		t.Fatalf("expected message visible again, body=%s", againRec.Body.String())
	}
}

func TestChangeMessageVisibility_invalidHandle(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/vis-queue"
	if err := store.PutQueue(ctx, "vis-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ChangeMessageVisibility", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{
		"QueueUrl":          {queueURL},
		"ReceiptHandle":     {"not-a-valid-handle"},
		"VisibilityTimeout": {"30"},
	})
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "ReceiptHandleIsInvalid") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestChangeMessageVisibility_missingVisibilityTimeout(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/vis-queue"
	if err := store.PutQueue(ctx, "vis-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest("POST", "/", nil), contracts.QueryOperation{
		Name: "ChangeMessageVisibility", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}, "ReceiptHandle": {"handle"}})
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "VisibilityTimeout is required") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestChangeMessageVisibilityBatch_partial(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/vis-batch"
	if err := store.PutQueue(ctx, "vis-batch", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: "vis-batch", Body: "payload", MD5Body: "abc",
		VisibleAfter: "2000-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	h := sqs.NewHandler(store, "us-east-1", "")
	req := httptest.NewRequest("POST", "/", nil)
	recvRec := httptest.NewRecorder()
	h.ServeOperation(recvRec, req, contracts.QueryOperation{
		Name: "ReceiveMessage", APIVersion: contracts.SQSAPIVersion,
	}, url.Values{"QueueUrl": {queueURL}, "VisibilityTimeout": {"3600"}})
	handle := extractReceiptHandle(recvRec.Body.String())
	if handle == "" {
		t.Fatalf("missing handle")
	}

	values := url.Values{"QueueUrl": {queueURL}}
	values.Set("ChangeMessageVisibilityBatchRequestEntry.1.Id", "bad")
	values.Set("ChangeMessageVisibilityBatchRequestEntry.1.ReceiptHandle", "not-valid")
	values.Set("ChangeMessageVisibilityBatchRequestEntry.1.VisibilityTimeout", "0")
	values.Set("ChangeMessageVisibilityBatchRequestEntry.2.Id", "good")
	values.Set("ChangeMessageVisibilityBatchRequestEntry.2.ReceiptHandle", handle)
	values.Set("ChangeMessageVisibilityBatchRequestEntry.2.VisibilityTimeout", "0")

	batchRec := httptest.NewRecorder()
	h.ServeOperation(batchRec, req, contracts.QueryOperation{
		Name: "ChangeMessageVisibilityBatch", APIVersion: contracts.SQSAPIVersion,
	}, values)
	if batchRec.Code != 200 {
		t.Fatalf("status=%d body=%s", batchRec.Code, batchRec.Body.String())
	}
	body := batchRec.Body.String()
	if strings.Count(body, "<ChangeMessageVisibilityBatchResultEntry>") != 1 {
		t.Fatalf("expected one success, body=%s", body)
	}
	if !strings.Contains(body, "ReceiptHandleIsInvalid") {
		t.Fatalf("expected invalid handle error, body=%s", body)
	}
}
