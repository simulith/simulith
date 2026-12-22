package sqs_test

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/protocol"
	"github.com/simulith/simulith/runtime/internal/services/dynamodb"
	"github.com/simulith/simulith/runtime/internal/services/sqs"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestServeJSONOperation_createQueue(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ddb := dynamodb.NewHandler(store, "us-east-1")
	sqsH := sqs.NewHandler(store, "us-east-1", "")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, ddb, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	body := `{"QueueName":"sdk-json-queue"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "AmazonSQS.CreateQueue")
	req.Host = "127.0.0.1:4566"

	rec := httptest.NewRecorder()
	jsonH.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("json: %v", err)
	}
	if !strings.Contains(out["QueueUrl"], "sdk-json-queue") {
		t.Fatalf("QueueUrl = %q", out["QueueUrl"])
	}
}

func TestServeJSONOperation_createQueue_idempotent(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	sqsH := sqs.NewHandler(store, "us-east-1", "")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, nil, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	body := `{"QueueName":"json-idem-queue"}`
	doCreate := func() string {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-amz-json-1.0")
		req.Header.Set("X-Amz-Target", "AmazonSQS.CreateQueue")
		req.Host = "127.0.0.1:4566"
		rec := httptest.NewRecorder()
		jsonH.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		var out map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("json: %v", err)
		}
		return out["QueueUrl"]
	}

	url1 := doCreate()
	url2 := doCreate()
	if url1 == "" || url1 != url2 {
		t.Fatalf("urls: first=%q second=%q", url1, url2)
	}
}

func TestServeJSONOperation_sendReceiveDelete(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	sqsH := sqs.NewHandler(store, "us-east-1", "")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, nil, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	createReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"QueueName":"loop-queue"}`))
	createReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	createReq.Header.Set("X-Amz-Target", "AmazonSQS.CreateQueue")
	createReq.Host = "127.0.0.1:4566"
	createRec := httptest.NewRecorder()
	jsonH.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("create status = %d", createRec.Code)
	}
	var created map[string]string
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)
	queueURL := created["QueueUrl"]

	sendBody := `{"QueueUrl":"` + queueURL + `","MessageBody":"hello json"}`
	sendReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(sendBody))
	sendReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	sendReq.Header.Set("X-Amz-Target", "AmazonSQS.SendMessage")
	sendRec := httptest.NewRecorder()
	jsonH.ServeHTTP(sendRec, sendReq)
	if sendRec.Code != http.StatusOK {
		t.Fatalf("send status = %d body=%s", sendRec.Code, sendRec.Body.String())
	}

	recvBody := `{"QueueUrl":"` + queueURL + `"}`
	recvReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(recvBody))
	recvReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	recvReq.Header.Set("X-Amz-Target", "AmazonSQS.ReceiveMessage")
	recvRec := httptest.NewRecorder()
	jsonH.ServeHTTP(recvRec, recvReq)
	if recvRec.Code != http.StatusOK {
		t.Fatalf("receive status = %d body=%s", recvRec.Code, recvRec.Body.String())
	}
	recvPayload, _ := io.ReadAll(recvRec.Body)
	var recvOut struct {
		Messages []struct {
			ReceiptHandle string `json:"ReceiptHandle"`
			Body          string `json:"Body"`
		} `json:"Messages"`
	}
	if err := json.Unmarshal(recvPayload, &recvOut); err != nil {
		t.Fatalf("receive json: %v", err)
	}
	if len(recvOut.Messages) == 0 || recvOut.Messages[0].Body != "hello json" {
		t.Fatalf("messages = %+v", recvOut.Messages)
	}

	delBody := `{"QueueUrl":"` + queueURL + `","ReceiptHandle":"` + recvOut.Messages[0].ReceiptHandle + `"}`
	delReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(delBody))
	delReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	delReq.Header.Set("X-Amz-Target", "AmazonSQS.DeleteMessage")
	delRec := httptest.NewRecorder()
	jsonH.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete status = %d body=%s", delRec.Code, delRec.Body.String())
	}
}

func TestServeJSONOperation_sendMessageAttributesReceiveAll(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	sqsH := sqs.NewHandler(store, "us-east-1", "")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, nil, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	createReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"QueueName":"attr-queue"}`))
	createReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	createReq.Header.Set("X-Amz-Target", "AmazonSQS.CreateQueue")
	createRec := httptest.NewRecorder()
	jsonH.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("create: %d", createRec.Code)
	}
	var created map[string]string
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)
	queueURL := created["QueueUrl"]

	sendBody := `{"QueueUrl":"` + queueURL + `","MessageBody":"x","MessageAttributes":{"Attr":{"StringValue":"v","DataType":"String"}}}`
	sendReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(sendBody))
	sendReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	sendReq.Header.Set("X-Amz-Target", "AmazonSQS.SendMessage")
	sendRec := httptest.NewRecorder()
	jsonH.ServeHTTP(sendRec, sendReq)
	if sendRec.Code != http.StatusOK {
		t.Fatalf("send: %d %s", sendRec.Code, sendRec.Body.String())
	}

	recvBody := `{"QueueUrl":"` + queueURL + `","MessageAttributeNames":["All"]}`
	recvReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(recvBody))
	recvReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	recvReq.Header.Set("X-Amz-Target", "AmazonSQS.ReceiveMessage")
	recvRec := httptest.NewRecorder()
	jsonH.ServeHTTP(recvRec, recvReq)
	if recvRec.Code != http.StatusOK {
		t.Fatalf("receive: %d %s", recvRec.Code, recvRec.Body.String())
	}
	var recvOut struct {
		Messages []struct {
			MessageAttributes map[string]struct {
				StringValue string `json:"StringValue"`
			} `json:"MessageAttributes"`
		} `json:"Messages"`
	}
	if err := json.Unmarshal(recvRec.Body.Bytes(), &recvOut); err != nil {
		t.Fatalf("json: %v", err)
	}
	if len(recvOut.Messages) == 0 {
		t.Fatal("no messages")
	}
	attrs := recvOut.Messages[0].MessageAttributes
	if attrs == nil || attrs["Attr"].StringValue != "v" {
		t.Fatalf("attrs: %v", attrs)
	}
}

func TestServeJSONOperation_receiveMessage_waitTimeSeconds(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	queueURL := "http://127.0.0.1:4566/000000000000/json-long-poll"
	if err := store.PutQueue(t.Context(), "json-long-poll", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	sqsH := sqs.NewHandler(store, "us-east-1", "")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, nil, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	body := `{"QueueUrl":"` + queueURL + `","WaitTimeSeconds":1}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "AmazonSQS.ReceiveMessage")
	rec := httptest.NewRecorder()
	start := time.Now()
	jsonH.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.TrimSpace(rec.Body.String()) != "{}" && !strings.Contains(rec.Body.String(), `"Messages"`) {
		// empty long poll may be {} or {"Messages":[]}
		var out struct {
			Messages []any `json:"Messages"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("body=%s", rec.Body.String())
		}
		if len(out.Messages) != 0 {
			t.Fatalf("expected no messages, body=%s", rec.Body.String())
		}
	}
	if time.Since(start) < 800*time.Millisecond {
		t.Fatalf("expected long poll wait, elapsed=%v", time.Since(start))
	}
}

func TestServeJSONOperation_getQueueUrl(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	queueURL := "http://127.0.0.1:4566/000000000000/json-url-queue"
	if err := store.PutQueue(t.Context(), "json-url-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	ddb := dynamodb.NewHandler(store, "us-east-1")
	sqsH := sqs.NewHandler(store, "us-east-1", "000000000000")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, ddb, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	body := `{"QueueName":"json-url-queue"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "AmazonSQS.GetQueueUrl")

	rec := httptest.NewRecorder()
	jsonH.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		QueueURL string `json:"QueueUrl"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("json: %v", err)
	}
	if out.QueueURL != queueURL {
		t.Fatalf("QueueUrl = %q want %q", out.QueueURL, queueURL)
	}
}

func TestServeJSONOperation_listQueues(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	queueURL := "http://127.0.0.1:4566/000000000000/json-list-queue"
	if err := store.PutQueue(t.Context(), "json-list-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	ddb := dynamodb.NewHandler(store, "us-east-1")
	sqsH := sqs.NewHandler(store, "us-east-1", "000000000000")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, ddb, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "AmazonSQS.ListQueues")

	rec := httptest.NewRecorder()
	jsonH.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		QueueURLs []string `json:"QueueUrls"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("json: %v", err)
	}
	if len(out.QueueURLs) != 1 || out.QueueURLs[0] != queueURL {
		t.Fatalf("QueueUrls = %+v", out.QueueURLs)
	}
}

func TestServeJSONOperation_deleteQueue(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	queueURL := "http://127.0.0.1:4566/000000000000/json-del-queue"
	if err := store.PutQueue(t.Context(), "json-del-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	ddb := dynamodb.NewHandler(store, "us-east-1")
	sqsH := sqs.NewHandler(store, "us-east-1", "000000000000")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, ddb, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	body := `{"QueueUrl":"` + queueURL + `"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "AmazonSQS.DeleteQueue")

	rec := httptest.NewRecorder()
	jsonH.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if strings.TrimSpace(rec.Body.String()) != "{}" {
		t.Fatalf("body = %s", rec.Body.String())
	}
	queue, err := store.GetQueue(t.Context(), "json-del-queue")
	if err != nil {
		t.Fatalf("GetQueue after delete = %v", err)
	}
	if !queue.IsDeleting() {
		t.Fatalf("expected deleting tombstone, got DeletedAt=%q", queue.DeletedAt)
	}
}

func TestServeJSONOperation_purgeQueue(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	queueURL := "http://127.0.0.1:4566/000000000000/json-purge-queue"
	ctx := t.Context()
	if err := store.PutQueue(ctx, "json-purge-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.PutMessage(ctx, state.StoredMessage{
		MessageID: "m1", QueueName: "json-purge-queue", Body: "x", MD5Body: "md5",
		VisibleAfter: time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("PutMessage: %v", err)
	}

	ddb := dynamodb.NewHandler(store, "us-east-1")
	sqsH := sqs.NewHandler(store, "us-east-1", "000000000000")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, ddb, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	body := `{"QueueUrl":"` + queueURL + `"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "AmazonSQS.PurgeQueue")

	rec := httptest.NewRecorder()
	jsonH.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "{}" {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	counts, err := store.GetQueueMessageCounts(ctx, "json-purge-queue")
	if err != nil {
		t.Fatalf("counts: %v", err)
	}
	if counts.Available != 0 {
		t.Fatalf("expected empty queue, got %+v", counts)
	}
}

func TestServeJSONOperation_setQueueAttributes(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	queueURL := "http://127.0.0.1:4566/000000000000/json-set-attr"
	if err := store.PutQueue(t.Context(), "json-set-attr", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	ddb := dynamodb.NewHandler(store, "us-east-1")
	sqsH := sqs.NewHandler(store, "us-east-1", "000000000000")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, ddb, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	body := `{"QueueUrl":"` + queueURL + `","Attributes":{"VisibilityTimeout":"45"}}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "AmazonSQS.SetQueueAttributes")

	rec := httptest.NewRecorder()
	jsonH.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if strings.TrimSpace(rec.Body.String()) != "{}" {
		t.Fatalf("body = %s", rec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"QueueUrl":"`+queueURL+`","AttributeNames":["VisibilityTimeout"]}`))
	getReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	getReq.Header.Set("X-Amz-Target", "AmazonSQS.GetQueueAttributes")
	getRec := httptest.NewRecorder()
	jsonH.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status = %d", getRec.Code)
	}
	var out struct {
		Attributes map[string]string `json:"Attributes"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &out); err != nil {
		t.Fatalf("json: %v", err)
	}
	if out.Attributes["VisibilityTimeout"] != "45" {
		t.Fatalf("VisibilityTimeout = %q", out.Attributes["VisibilityTimeout"])
	}
}

func TestServeJSONOperation_getQueueAttributes_notFound(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ddb := dynamodb.NewHandler(store, "us-east-1")
	sqsH := sqs.NewHandler(store, "us-east-1", "000000000000")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, ddb, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	body := `{"QueueUrl":"http://127.0.0.1:4566/000000000000/missing-json-q","AttributeNames":["All"]}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "AmazonSQS.GetQueueAttributes")

	rec := httptest.NewRecorder()
	jsonH.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("x-amzn-errortype"); got != "AWS.SimpleQueueService.NonExistentQueue" {
		t.Fatalf("x-amzn-errortype = %q want AWS.SimpleQueueService.NonExistentQueue", got)
	}
	if !strings.Contains(rec.Body.String(), "com.amazonaws.sqs#QueueDoesNotExist") {
		t.Fatalf("body = %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "AWS.SimpleQueueService.NonExistentQueue") {
		t.Fatalf("body should include query error code: %s", rec.Body.String())
	}
}

func TestServeJSONOperation_getQueueAttributes(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	queueURL := "http://127.0.0.1:4566/000000000000/json-attr-queue"
	if err := store.PutQueue(ctx, "json-attr-queue", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	ddb := dynamodb.NewHandler(store, "us-east-1")
	sqsH := sqs.NewHandler(store, "us-east-1", "000000000000")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, ddb, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	body := `{"QueueUrl":"` + queueURL + `","AttributeNames":["All"]}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "AmazonSQS.GetQueueAttributes")

	rec := httptest.NewRecorder()
	jsonH.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Attributes map[string]string `json:"Attributes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("json: %v", err)
	}
	if !strings.Contains(out.Attributes["QueueArn"], "json-attr-queue") {
		t.Fatalf("Attributes = %+v", out.Attributes)
	}
	if out.Attributes["VisibilityTimeout"] != "30" {
		t.Fatalf("VisibilityTimeout = %q", out.Attributes["VisibilityTimeout"])
	}
}

func TestServeJSONOperation_sendMessageBatch(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	queueURL := "http://127.0.0.1:4566/000000000000/json-batch-q"
	if err := store.PutQueue(t.Context(), "json-batch-q", queueURL, nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}

	sqsH := sqs.NewHandler(store, "us-east-1", "")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, nil, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	body := `{"QueueUrl":"` + queueURL + `","Entries":[{"Id":"1","MessageBody":"a"},{"Id":"2","MessageBody":""}]}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "AmazonSQS.SendMessageBatch")
	rec := httptest.NewRecorder()
	jsonH.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Successful []struct {
			Id        string `json:"Id"`
			MessageId string `json:"MessageId"`
		} `json:"Successful"`
		Failed []struct {
			Id   string `json:"Id"`
			Code string `json:"Code"`
		} `json:"Failed"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("json: %v", err)
	}
	if len(out.Successful) != 1 || out.Successful[0].Id != "1" || out.Successful[0].MessageId == "" {
		t.Fatalf("Successful = %+v", out.Successful)
	}
	if len(out.Failed) != 1 || out.Failed[0].Id != "2" {
		t.Fatalf("Failed = %+v", out.Failed)
	}
}

func TestServeJSONOperation_listDeadLetterSourceQueues_redrive(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	srcURL := "http://127.0.0.1:4566/000000000000/work-q"
	dlqURL := "http://127.0.0.1:4566/000000000000/my-dlq"
	if err := store.PutQueue(t.Context(), "work-q", srcURL, nil); err != nil {
		t.Fatalf("PutQueue src: %v", err)
	}
	if err := store.PutQueue(t.Context(), "my-dlq", dlqURL, nil); err != nil {
		t.Fatalf("PutQueue dlq: %v", err)
	}

	ddb := dynamodb.NewHandler(store, "us-east-1")
	sqsH := sqs.NewHandler(store, "us-east-1", "")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, ddb, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	dlqArn := "arn:aws:sqs:us-east-1:000000000000:my-dlq"
	policy := `{"deadLetterTargetArn":"` + dlqArn + `","maxReceiveCount":3}`
	setBody := `{"QueueUrl":"` + srcURL + `","Attributes":{"RedrivePolicy":` + jsonStringLiteral(policy) + `}}`
	setReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(setBody))
	setReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	setReq.Header.Set("X-Amz-Target", "AmazonSQS.SetQueueAttributes")
	setRec := httptest.NewRecorder()
	jsonH.ServeHTTP(setRec, setReq)
	if setRec.Code != http.StatusOK {
		t.Fatalf("set status = %d body=%s", setRec.Code, setRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"QueueUrl":"`+dlqURL+`"}`))
	listReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	listReq.Header.Set("X-Amz-Target", "AmazonSQS.ListDeadLetterSourceQueues")
	listRec := httptest.NewRecorder()
	jsonH.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d body=%s", listRec.Code, listRec.Body.String())
	}
	var listOut struct {
		QueueUrls []string `json:"queueUrls"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listOut); err != nil {
		t.Fatalf("json: %v", err)
	}
	if len(listOut.QueueUrls) != 1 || listOut.QueueUrls[0] != srcURL {
		t.Fatalf("QueueUrls = %v want [%s]", listOut.QueueUrls, srcURL)
	}
}

func jsonStringLiteral(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func TestServeJSONOperation_listDeadLetterSourceQueues_afterCreateAndSet(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ddb := dynamodb.NewHandler(store, "us-east-1")
	sqsH := sqs.NewHandler(store, "us-east-1", "")
	jsonH, err := protocol.NewAWSJSONHandler(slog.Default(), config.Auth{Region: "us-east-1"}, ddb, sqsH, nil)
	if err != nil {
		t.Fatalf("NewAWSJSONHandler: %v", err)
	}

	srcName := "redrive-src-q"
	dlqName := "redrive-dlq-q"
	const queueHost = "127.0.0.1:4566"
	for _, name := range []string{srcName, dlqName} {
		body, _ := json.Marshal(map[string]string{"QueueName": name})
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
		req.Host = queueHost
		req.Header.Set("Content-Type", "application/x-amz-json-1.0")
		req.Header.Set("X-Amz-Target", "AmazonSQS.CreateQueue")
		rec := httptest.NewRecorder()
		jsonH.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("create %s status=%d body=%s", name, rec.Code, rec.Body.String())
		}
	}

	srcURL := "http://" + queueHost + "/000000000000/" + srcName
	dlqURL := "http://" + queueHost + "/000000000000/" + dlqName
	dlqArn := "arn:aws:sqs:us-east-1:000000000000:" + dlqName
	policy := fmt.Sprintf(`{"deadLetterTargetArn":%q,"maxReceiveCount":3}`, dlqArn)
	setPayload, _ := json.Marshal(map[string]any{
		"QueueUrl":   srcURL,
		"Attributes": map[string]string{"RedrivePolicy": policy},
	})
	setReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(setPayload)))
	setReq.Host = queueHost
	setReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	setReq.Header.Set("X-Amz-Target", "AmazonSQS.SetQueueAttributes")
	setRec := httptest.NewRecorder()
	jsonH.ServeHTTP(setRec, setReq)
	if setRec.Code != http.StatusOK {
		t.Fatalf("set status=%d body=%s", setRec.Code, setRec.Body.String())
	}

	q, err := store.GetQueue(t.Context(), srcName)
	if err != nil {
		t.Fatalf("GetQueue: %v", err)
	}
	t.Logf("stored attributes_json=%s", string(q.Attributes))

	listReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"QueueUrl":"`+dlqURL+`"}`))
	listReq.Host = queueHost
	listReq.Header.Set("Content-Type", "application/x-amz-json-1.0")
	listReq.Header.Set("X-Amz-Target", "AmazonSQS.ListDeadLetterSourceQueues")
	listRec := httptest.NewRecorder()
	jsonH.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	var listOut struct {
		QueueUrls []string `json:"queueUrls"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listOut); err != nil {
		t.Fatalf("json: %v", err)
	}
	if len(listOut.QueueUrls) != 1 || listOut.QueueUrls[0] != srcURL {
		t.Fatalf("QueueUrls = %v want [%s]", listOut.QueueUrls, srcURL)
	}
}
