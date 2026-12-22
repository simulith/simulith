package admin_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/simulith/simulith/runtime/internal/admin"
)

func TestRecorder_BasicRecordAndList(t *testing.T) {
	rec := admin.NewRecorder(10)
	rec.Record(&admin.InspectorRequest{
		Method:     "POST",
		Path:       "/",
		Service:    "dynamodb",
		Action:     "PutItem",
		StatusCode: 200,
	})
	rec.Record(&admin.InspectorRequest{
		Method:     "POST",
		Path:       "/",
		Service:    "dynamodb",
		Action:     "GetItem",
		StatusCode: 400,
		Error:      "ResourceNotFoundException: Table not found",
	})

	list, total, errCount := rec.List(10, "", "", "")
	if total != 2 {
		t.Fatalf("expected total 2, got %d", total)
	}
	if errCount != 1 {
		t.Fatalf("expected 1 error, got %d", errCount)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 items returned, got %d", len(list))
	}
	// Newest first
	if list[0].Action != "GetItem" || list[1].Action != "PutItem" {
		t.Errorf("unexpected ordering: [0]=%s, [1]=%s", list[0].Action, list[1].Action)
	}
}

func TestRecorder_CapacityEviction(t *testing.T) {
	rec := admin.NewRecorder(3)
	for i := 1; i <= 5; i++ {
		rec.Record(&admin.InspectorRequest{
			Action:     fmt.Sprintf("Op%d", i),
			StatusCode: 200,
		})
	}

	list, total, _ := rec.List(10, "", "", "")
	if total != 3 {
		t.Fatalf("expected total 3, got %d", total)
	}
	if list[0].Action != "Op5" || list[1].Action != "Op4" || list[2].Action != "Op3" {
		t.Fatalf("expected Op5, Op4, Op3; got %s, %s, %s", list[0].Action, list[1].Action, list[2].Action)
	}
}

func TestRecorder_Filters(t *testing.T) {
	rec := admin.NewRecorder(10)
	rec.Record(&admin.InspectorRequest{
		Service:     "dynamodb",
		Action:      "PutItem",
		StatusCode:  200,
		RequestBody: `{"TableName":"Music"}`,
	})
	rec.Record(&admin.InspectorRequest{
		Service:    "s3",
		Action:     "GetObject",
		StatusCode: 404,
		Error:      "NoSuchKey: The specified key does not exist",
	})
	rec.Record(&admin.InspectorRequest{
		Service:    "sqs",
		Action:     "SendMessage",
		StatusCode: 500,
		Error:      "InternalError: queue locked",
	})

	// Service filter
	s3List, _, _ := rec.List(10, "s3", "", "")
	if len(s3List) != 1 || s3List[0].Action != "GetObject" {
		t.Fatalf("expected 1 s3 request, got %v", s3List)
	}

	// Status filter: errors
	errList, _, errCount := rec.List(10, "", "errors", "")
	if len(errList) != 2 || errCount != 2 {
		t.Fatalf("expected 2 errors, got %d (errCount %d)", len(errList), errCount)
	}

	// Status filter: 4xx
	list4xx, _, _ := rec.List(10, "", "4xx", "")
	if len(list4xx) != 1 || list4xx[0].StatusCode != 404 {
		t.Fatalf("expected 1 4xx, got %v", list4xx)
	}

	// Status filter: 5xx
	list5xx, _, _ := rec.List(10, "", "5xx", "")
	if len(list5xx) != 1 || list5xx[0].StatusCode != 500 {
		t.Fatalf("expected 1 5xx, got %v", list5xx)
	}

	// Search filter by body or action
	searchList, _, _ := rec.List(10, "", "", "music")
	if len(searchList) != 1 || searchList[0].Action != "PutItem" {
		t.Fatalf("expected 1 search result for 'music', got %v", searchList)
	}
}

func TestRecorder_Clear(t *testing.T) {
	rec := admin.NewRecorder(10)
	rec.Record(&admin.InspectorRequest{Action: "PutItem", StatusCode: 200})
	rec.Clear()

	list, total, _ := rec.List(10, "", "", "")
	if total != 0 || len(list) != 0 {
		t.Fatalf("expected 0 after clear, got %d", total)
	}
}

func TestRecorder_WrapMiddleware(t *testing.T) {
	rec := admin.NewRecorder(10)
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"__type":"ValidationException","message":"Bad field"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	wrapped := rec.Wrap(inner)

	// Normal request
	req1 := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{"TableName":"Test"}`)))
	req1.Header.Set("X-Amz-Target", "DynamoDB_20120810.PutItem")
	req1.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential=test/20261007/us-east-1/dynamodb/aws4_request, SignedHeaders=host, Signature=abcdef123456")
	w1 := httptest.NewRecorder()
	wrapped.ServeHTTP(w1, req1)

	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w1.Code)
	}

	// Error request
	req2 := httptest.NewRequest(http.MethodPost, "/fail", bytes.NewReader([]byte(`{}`)))
	w2 := httptest.NewRecorder()
	wrapped.ServeHTTP(w2, req2)

	if w2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w2.Code)
	}

	// Ignored request (health)
	reqHealth := httptest.NewRequest(http.MethodGet, "/health", nil)
	wHealth := httptest.NewRecorder()
	wrapped.ServeHTTP(wHealth, reqHealth)

	// Verify recorder captured 2 requests (not health)
	list, total, errCount := rec.List(10, "", "", "")
	if total != 2 {
		t.Fatalf("expected 2 recorded requests, got %d", total)
	}
	if errCount != 1 {
		t.Fatalf("expected 1 error, got %d", errCount)
	}

	// Check error extraction
	if list[0].Error != "ValidationException: Bad field" {
		t.Errorf("unexpected error string: %s", list[0].Error)
	}

	// Check header redaction
	authVal := list[1].Headers["Authorization"]
	if authVal == "" || bytes.Contains([]byte(authVal), []byte("abcdef123456")) {
		t.Errorf("expected redacted auth header, got %s", authVal)
	}
}

func TestHandler_InspectorEndpoints(t *testing.T) {
	mux := http.NewServeMux()
	store := testStore(t)
	adminHandler := admin.Register(mux, store, testCfg())

	// Pre-populate recorder
	adminHandler.Recorder().Record(&admin.InspectorRequest{
		Method:     "POST",
		Path:       "/",
		Service:    "dynamodb",
		Action:     "PutItem",
		StatusCode: 200,
	})
	adminHandler.Recorder().Record(&admin.InspectorRequest{
		Method:     "GET",
		Path:       "/mybucket/file.txt",
		Service:    "s3",
		Action:     "GetObject",
		StatusCode: 404,
		Error:      "NoSuchKey: File not found",
	})

	// GET /_simulith/v1/inspector/requests
	req := httptest.NewRequest(http.MethodGet, "/_simulith/v1/inspector/requests?status=errors", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp admin.InspectorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("json decode: %v", err)
	}
	if resp.Status != "ok" {
		t.Fatalf("expected status ok, got %s", resp.Status)
	}
	if resp.TotalRecorded != 2 || resp.ErrorCount != 1 {
		t.Errorf("unexpected counts: total=%d, errors=%d", resp.TotalRecorded, resp.ErrorCount)
	}
	if len(resp.Requests) != 1 || resp.Requests[0].Action != "GetObject" {
		t.Errorf("expected 1 filtered error request, got %v", resp.Requests)
	}

	// Method validation: POST /_simulith/v1/inspector/requests -> 405
	postReq := httptest.NewRequest(http.MethodPost, "/_simulith/v1/inspector/requests", nil)
	wPost := httptest.NewRecorder()
	mux.ServeHTTP(wPost, postReq)
	if wPost.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on POST requests, got %d", wPost.Code)
	}

	// POST /_simulith/v1/inspector/clear
	clearReq := httptest.NewRequest(http.MethodPost, "/_simulith/v1/inspector/clear", nil)
	wClear := httptest.NewRecorder()
	mux.ServeHTTP(wClear, clearReq)
	if wClear.Code != http.StatusOK {
		t.Fatalf("expected 200 on clear, got %d", wClear.Code)
	}

	// Verify buffer is empty
	checkReq := httptest.NewRequest(http.MethodGet, "/_simulith/v1/inspector/requests", nil)
	wCheck := httptest.NewRecorder()
	mux.ServeHTTP(wCheck, checkReq)
	var checkResp admin.InspectorResponse
	_ = json.Unmarshal(wCheck.Body.Bytes(), &checkResp)
	if len(checkResp.Requests) != 0 || checkResp.TotalRecorded != 0 {
		t.Fatalf("expected 0 requests after clear, got %d", checkResp.TotalRecorded)
	}
}

func TestDetectWarnings_PostelLaw(t *testing.T) {
	ddbWarn := admin.DetectWarnings("dynamodb", "UpdateTable", []byte(`{"TableName":"T","TableClass":"STANDARD_IA","WarmThroughput":{}}`))
	if len(ddbWarn) != 2 {
		t.Fatalf("expected 2 ddb warnings, got %d: %v", len(ddbWarn), ddbWarn)
	}

	sqsWarn := admin.DetectWarnings("sqs", "SetQueueAttributes", []byte(`QueueUrl=url&Attributes.1.Name=SqsManagedSseEnabled`))
	if len(sqsWarn) != 1 {
		t.Fatalf("expected 1 sqs warning, got %d: %v", len(sqsWarn), sqsWarn)
	}

	ssmWarn := admin.DetectWarnings("ssm", "PutParameter", []byte(`{"Name":"/p","Tier":"Advanced"}`))
	if len(ssmWarn) != 1 {
		t.Fatalf("expected 1 ssm warning, got %d: %v", len(ssmWarn), ssmWarn)
	}
}

func TestExtractError(t *testing.T) {
	// JSON
	jsonErr := admin.ExtractError(400, []byte(`{"__type":"com.amazonaws.dynamodb.v20120810#ResourceNotFoundException","message":"Table not found"}`))
	if jsonErr != "ResourceNotFoundException: Table not found" {
		t.Errorf("unexpected JSON error: %s", jsonErr)
	}

	// XML
	xmlErr := admin.ExtractError(404, []byte(`<Error><Code>NoSuchBucket</Code><Message>Bucket missing</Message></Error>`))
	if xmlErr != "NoSuchBucket: Bucket missing" {
		t.Errorf("unexpected XML error: %s", xmlErr)
	}
}

func TestRecorder_ConcurrentSafe(t *testing.T) {
	rec := admin.NewRecorder(50)
	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				rec.Record(&admin.InspectorRequest{
					Action:     fmt.Sprintf("Op-%d-%d", id, j),
					StatusCode: 200,
				})
				_, _, _ = rec.List(10, "", "", "")
			}
		}(i)
	}

	wg.Wait()
	_, total, _ := rec.List(100, "", "", "")
	if total != 50 {
		t.Fatalf("expected total 50 at capacity limit, got %d", total)
	}
}
