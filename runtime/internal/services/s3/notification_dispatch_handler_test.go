package s3

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
)

type recordingLambdaInvoker struct {
	mu    sync.Mutex
	calls []lambdaInvokeCall
}

type lambdaInvokeCall struct {
	functionName string
	event        map[string]any
}

func (r *recordingLambdaInvoker) InvokeAsync(_ context.Context, functionName string, event []byte) {
	var payload map[string]any
	_ = json.Unmarshal(event, &payload)
	r.mu.Lock()
	r.calls = append(r.calls, lambdaInvokeCall{functionName: functionName, event: payload})
	r.mu.Unlock()
}

func (r *recordingLambdaInvoker) lastCall() (lambdaInvokeCall, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.calls) == 0 {
		return lambdaInvokeCall{}, false
	}
	return r.calls[len(r.calls)-1], true
}

func TestHandler_putObject_dispatchesNotification(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	rec := &recordingLambdaInvoker{}
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)
	h.Lambda = rec

	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, httptest.NewRequest(http.MethodPut, "/notify-bucket", nil))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateBucket status = %d", createRec.Code)
	}

	putBody := `<?xml version="1.0" encoding="UTF-8"?>
<NotificationConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <LambdaFunctionConfiguration>
    <Id>cfg1</Id>
    <LambdaFunctionArn>arn:aws:lambda:us-east-1:000000000000:function:evt-fn</LambdaFunctionArn>
    <Event>s3:ObjectCreated:*</Event>
    <Filter>
      <S3Key>
        <FilterRule><Name>prefix</Name><Value>in/</Value></FilterRule>
      </S3Key>
    </Filter>
  </LambdaFunctionConfiguration>
</NotificationConfiguration>`
	putNotif := httptest.NewRequest(http.MethodPut, "/notify-bucket?notification", strings.NewReader(putBody))
	putNotif.Header.Set("Content-Type", "application/xml")
	putNotifRec := httptest.NewRecorder()
	h.ServeHTTP(putNotifRec, putNotif)
	if putNotifRec.Code != http.StatusOK {
		t.Fatalf("PutNotification status = %d", putNotifRec.Code)
	}

	putObj := httptest.NewRequest(http.MethodPut, "/notify-bucket/in/obj.txt", strings.NewReader("hello"))
	putObjRec := httptest.NewRecorder()
	h.ServeHTTP(putObjRec, putObj)
	if putObjRec.Code != http.StatusOK {
		t.Fatalf("PutObject status = %d body=%s", putObjRec.Code, putObjRec.Body.String())
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		if call, ok := rec.lastCall(); ok {
			if call.functionName != "evt-fn" {
				t.Fatalf("function = %q", call.functionName)
			}
			records, _ := call.event["Records"].([]any)
			if len(records) != 1 {
				t.Fatalf("records = %v", call.event["Records"])
			}
			rec0, _ := records[0].(map[string]any)
			if rec0["eventName"] != "ObjectCreated:Put" {
				t.Fatalf("eventName = %v", rec0["eventName"])
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("expected lambda invoke")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestHandler_putObject_skipsNonMatchingPrefix(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	rec := &recordingLambdaInvoker{}
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)
	h.Lambda = rec

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/pfx-bucket", nil))

	putBody := `<?xml version="1.0" encoding="UTF-8"?>
<NotificationConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <LambdaFunctionConfiguration>
    <LambdaFunctionArn>arn:aws:lambda:us-east-1:000000000000:function:evt-fn</LambdaFunctionArn>
    <Event>s3:ObjectCreated:*</Event>
    <Filter><S3Key><FilterRule><Name>prefix</Name><Value>in/</Value></FilterRule></S3Key></Filter>
  </LambdaFunctionConfiguration>
</NotificationConfiguration>`
	putNotif := httptest.NewRequest(http.MethodPut, "/pfx-bucket?notification", strings.NewReader(putBody))
	putNotif.Header.Set("Content-Type", "application/xml")
	h.ServeHTTP(httptest.NewRecorder(), putNotif)

	putObj := httptest.NewRequest(http.MethodPut, "/pfx-bucket/out/skip.txt", strings.NewReader("x"))
	h.ServeHTTP(httptest.NewRecorder(), putObj)

	time.Sleep(100 * time.Millisecond)
	rec.mu.Lock()
	n := len(rec.calls)
	rec.mu.Unlock()
	if n != 0 {
		t.Fatalf("expected 0 invokes, got %d", n)
	}
}

type recordingSNSNotifier struct {
	mu     sync.Mutex
	topics []string
	bodies []string
}

func (r *recordingSNSNotifier) PublishBucketNotification(_ context.Context, topicARN string, message []byte) {
	r.mu.Lock()
	r.topics = append(r.topics, topicARN)
	r.bodies = append(r.bodies, string(message))
	r.mu.Unlock()
}

func TestHandler_putObject_dispatchesSNSNotification(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	snsRec := &recordingSNSNotifier{}
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)
	h.SNS = snsRec

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/sns-bucket", nil))

	putBody := `<?xml version="1.0" encoding="UTF-8"?>
<NotificationConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <TopicConfiguration>
    <Id>sns1</Id>
    <Topic>arn:aws:sns:us-east-1:000000000000:uploads</Topic>
    <Event>s3:ObjectCreated:*</Event>
  </TopicConfiguration>
</NotificationConfiguration>`
	putNotif := httptest.NewRequest(http.MethodPut, "/sns-bucket?notification", strings.NewReader(putBody))
	putNotif.Header.Set("Content-Type", "application/xml")
	h.ServeHTTP(httptest.NewRecorder(), putNotif)

	putObj := httptest.NewRequest(http.MethodPut, "/sns-bucket/file.bin", strings.NewReader("data"))
	h.ServeHTTP(httptest.NewRecorder(), putObj)

	snsRec.mu.Lock()
	n := len(snsRec.topics)
	topic := ""
	if n > 0 {
		topic = snsRec.topics[0]
	}
	snsRec.mu.Unlock()
	if n != 1 || topic != "arn:aws:sns:us-east-1:000000000000:uploads" {
		t.Fatalf("sns publishes = %d topic=%q", n, topic)
	}
}
