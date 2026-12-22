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

func TestTagQueueListUntag(t *testing.T) {
	t.Parallel()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h := sqs.NewHandler(store, "us-east-1", "000000000000")

	req := httptest.NewRequest("POST", "http://127.0.0.1:4566/", nil)
	op := contracts.QueryOperation{Name: "CreateQueue", APIVersion: contracts.SQSAPIVersion}
	values := url.Values{"QueueName": {"tagged-q"}}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, req, op, values)
	if rec.Code != 200 {
		t.Fatalf("create queue: %d %s", rec.Code, rec.Body.String())
	}
	queueURL := extractQueueURL(rec.Body.String())

	tagOp := contracts.QueryOperation{Name: "TagQueue", APIVersion: contracts.SQSAPIVersion}
	tagValues := url.Values{
		"QueueUrl":    {queueURL},
		"Tag.1.Key":   {"Environment"},
		"Tag.1.Value": {"dev"},
		"Tag.2.Key":   {"Team"},
		"Tag.2.Value": {"platform"},
	}
	rec = httptest.NewRecorder()
	h.ServeOperation(rec, req, tagOp, tagValues)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "TagQueueResponse") {
		t.Fatalf("tag queue: %d %s", rec.Code, rec.Body.String())
	}

	listOp := contracts.QueryOperation{Name: "ListQueueTags", APIVersion: contracts.SQSAPIVersion}
	rec = httptest.NewRecorder()
	h.ServeOperation(rec, req, listOp, url.Values{"QueueUrl": {queueURL}})
	if rec.Code != 200 {
		t.Fatalf("list tags: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<Key>Environment</Key>") || !strings.Contains(body, "<Value>dev</Value>") {
		t.Fatalf("unexpected list tags body: %s", body)
	}

	untagOp := contracts.QueryOperation{Name: "UntagQueue", APIVersion: contracts.SQSAPIVersion}
	rec = httptest.NewRecorder()
	h.ServeOperation(rec, req, untagOp, url.Values{
		"QueueUrl":  {queueURL},
		"TagKey.1":  {"Team"},
	})
	if rec.Code != 200 {
		t.Fatalf("untag queue: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeOperation(rec, req, listOp, url.Values{"QueueUrl": {queueURL}})
	body = rec.Body.String()
	if strings.Contains(body, "Team") || !strings.Contains(body, "Environment") {
		t.Fatalf("after untag: %s", body)
	}
}

func extractQueueURL(body string) string {
	const open = "<QueueUrl>"
	const close = "</QueueUrl>"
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
