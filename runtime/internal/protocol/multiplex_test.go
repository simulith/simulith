package protocol_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol"
	"github.com/simulith/simulith/runtime/internal/services/dynamodb"
	"github.com/simulith/simulith/runtime/internal/services/sqs"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testMultiplexHandler(t *testing.T) *protocol.AWSMultiplexHandler {
	t.Helper()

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
	queryH, err := protocol.NewAWSQueryHandler(slog.Default(), config.Auth{Region: "us-east-1"}, sqsH, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewAWSQueryHandler: %v", err)
	}
	return protocol.NewAWSMultiplexHandler(jsonH, queryH)
}

func TestMultiplex_createQueue(t *testing.T) {
	t.Parallel()

	h := testMultiplexHandler(t)
	body := "Action=CreateQueue&QueueName=test-queue&Version=2012-11-05"
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Host = "127.0.0.1:4566"

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "CreateQueueResponse") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestMultiplex_sendMessage(t *testing.T) {
	t.Parallel()

	h := testMultiplexHandler(t)

	createBody := "Action=CreateQueue&QueueName=send-queue&Version=2012-11-05"
	createReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(createBody))
	createReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	createReq.Host = "127.0.0.1:4566"
	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, createReq)
	if createRec.Code != 200 {
		t.Fatalf("create status = %d body=%s", createRec.Code, createRec.Body.String())
	}

	sendBody := "Action=SendMessage&Version=2012-11-05&QueueUrl=" +
		url.QueryEscape("http://127.0.0.1:4566/000000000000/send-queue") +
		"&MessageBody=hello"
	sendReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(sendBody))
	sendReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	sendReq.Host = "127.0.0.1:4566"
	sendRec := httptest.NewRecorder()
	h.ServeHTTP(sendRec, sendReq)

	if sendRec.Code != 200 {
		t.Fatalf("send status = %d body=%s", sendRec.Code, sendRec.Body.String())
	}
	if !strings.Contains(sendRec.Body.String(), "SendMessageResponse") {
		t.Fatalf("body = %s", sendRec.Body.String())
	}
}

func TestMultiplex_receiveMessage(t *testing.T) {
	t.Parallel()

	h := testMultiplexHandler(t)
	queueURL := "http://127.0.0.1:4566/000000000000/recv-queue"

	createBody := "Action=CreateQueue&QueueName=recv-queue&Version=2012-11-05"
	createReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(createBody))
	createReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	createReq.Host = "127.0.0.1:4566"
	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, createReq)
	if createRec.Code != 200 {
		t.Fatalf("create: %d", createRec.Code)
	}

	sendBody := "Action=SendMessage&Version=2012-11-05&QueueUrl=" + url.QueryEscape(queueURL) + "&MessageBody=hi"
	sendReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(sendBody))
	sendReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	sendReq.Host = "127.0.0.1:4566"
	sendRec := httptest.NewRecorder()
	h.ServeHTTP(sendRec, sendReq)
	if sendRec.Code != 200 {
		t.Fatalf("send: %d", sendRec.Code)
	}

	recvBody := "Action=ReceiveMessage&Version=2012-11-05&QueueUrl=" + url.QueryEscape(queueURL)
	recvReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(recvBody))
	recvReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recvReq.Host = "127.0.0.1:4566"
	recvRec := httptest.NewRecorder()
	h.ServeHTTP(recvRec, recvReq)
	if recvRec.Code != 200 {
		t.Fatalf("receive: %d body=%s", recvRec.Code, recvRec.Body.String())
	}
	if !strings.Contains(recvRec.Body.String(), "<Body>hi</Body>") {
		t.Fatalf("body = %s", recvRec.Body.String())
	}
}

func TestMultiplex_deleteMessage(t *testing.T) {
	t.Parallel()

	h := testMultiplexHandler(t)
	queueURL := "http://127.0.0.1:4566/000000000000/del-queue"

	createBody := "Action=CreateQueue&QueueName=del-queue&Version=2012-11-05"
	createReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(createBody))
	createReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	createReq.Host = "127.0.0.1:4566"
	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, createReq)
	if createRec.Code != 200 {
		t.Fatalf("create: %d", createRec.Code)
	}

	sendBody := "Action=SendMessage&Version=2012-11-05&QueueUrl=" + url.QueryEscape(queueURL) + "&MessageBody=ack-me"
	sendReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(sendBody))
	sendReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	sendReq.Host = "127.0.0.1:4566"
	sendRec := httptest.NewRecorder()
	h.ServeHTTP(sendRec, sendReq)
	if sendRec.Code != 200 {
		t.Fatalf("send: %d", sendRec.Code)
	}

	recvBody := "Action=ReceiveMessage&Version=2012-11-05&QueueUrl=" + url.QueryEscape(queueURL)
	recvReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(recvBody))
	recvReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recvReq.Host = "127.0.0.1:4566"
	recvRec := httptest.NewRecorder()
	h.ServeHTTP(recvRec, recvReq)
	if recvRec.Code != 200 {
		t.Fatalf("receive: %d body=%s", recvRec.Code, recvRec.Body.String())
	}
	handle := extractReceiptHandle(recvRec.Body.String())
	if handle == "" {
		t.Fatalf("missing handle: %s", recvRec.Body.String())
	}

	delBody := "Action=DeleteMessage&Version=2012-11-05&QueueUrl=" + url.QueryEscape(queueURL) +
		"&ReceiptHandle=" + url.QueryEscape(handle)
	delReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(delBody))
	delReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	delReq.Host = "127.0.0.1:4566"
	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, delReq)
	if delRec.Code != 200 {
		t.Fatalf("delete: %d body=%s", delRec.Code, delRec.Body.String())
	}
	if !strings.Contains(delRec.Body.String(), "DeleteMessageResponse") {
		t.Fatalf("body = %s", delRec.Body.String())
	}

	recv2Body := "Action=ReceiveMessage&Version=2012-11-05&QueueUrl=" + url.QueryEscape(queueURL)
	recv2Req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(recv2Body))
	recv2Req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recv2Req.Host = "127.0.0.1:4566"
	recv2Rec := httptest.NewRecorder()
	h.ServeHTTP(recv2Rec, recv2Req)
	if recv2Rec.Code != 200 {
		t.Fatalf("receive after delete: %d", recv2Rec.Code)
	}
	if strings.Contains(recv2Rec.Body.String(), "<Message>") {
		t.Fatalf("expected empty queue, body=%s", recv2Rec.Body.String())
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

func TestMultiplex_dynamoDBJSONUnchanged(t *testing.T) {
	t.Parallel()

	h := testMultiplexHandler(t)
	body := `{"TableName":"Demo","KeySchema":[{"AttributeName":"id","KeyType":"HASH"}],"AttributeDefinitions":[{"AttributeName":"id","AttributeType":"S"}]}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", contracts.MediaTypeJSON10)
	req.Header.Set("X-Amz-Target", "DynamoDB_20120810.CreateTable")

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "TableDescription") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestIsAWSQueryRequest(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodPost, "/", io.NopCloser(strings.NewReader("Action=CreateQueue")))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if !protocol.IsAWSQueryRequest(req, []byte("Action=CreateQueue")) {
		t.Fatal("expected query request")
	}
}
