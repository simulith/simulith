package sns_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/services/sns"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testHandler(t *testing.T) (*sns.Handler, state.SNSStore) {
	t.Helper()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return sns.NewHandler(store, "us-east-1", ""), store
}

func TestSNS_setTopicAttributes(t *testing.T) {
	t.Parallel()
	h, _ := testHandler(t)

	createOp := contracts.QueryOperation{Name: "CreateTopic", EndpointPrefix: "sns", APIVersion: contracts.SNSAPIVersion}
	createValues := url.Values{
		"Action":  {"CreateTopic"},
		"Version": {contracts.SNSAPIVersion},
		"Name":    {"attr-demo"},
	}
	createReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(createValues.Encode()))
	createReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	createRec := httptest.NewRecorder()
	if !h.ServeOperation(createRec, createReq, createOp, createValues) {
		t.Fatal("CreateTopic")
	}

	topicARN := sns.TopicARN("us-east-1", "000000000000", "attr-demo")
	setOp := contracts.QueryOperation{Name: "SetTopicAttributes", EndpointPrefix: "sns", APIVersion: contracts.SNSAPIVersion}
	setValues := url.Values{
		"Action":         {"SetTopicAttributes"},
		"Version":        {contracts.SNSAPIVersion},
		"TopicArn":       {topicARN},
		"AttributeName":  {"HTTPSuccessFeedbackSampleRate"},
		"AttributeValue": {"0"},
	}
	setReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(setValues.Encode()))
	setReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	setRec := httptest.NewRecorder()
	if !h.ServeOperation(setRec, setReq, setOp, setValues) {
		t.Fatal("SetTopicAttributes not handled")
	}
	if setRec.Code != http.StatusOK || !strings.Contains(setRec.Body.String(), "SetTopicAttributesResult") {
		t.Fatalf("unexpected set body: %s", setRec.Body.String())
	}

	setValues.Set("AttributeName", "DisplayName")
	setValues.Set("AttributeValue", "My alarm topic")
	setRec2 := httptest.NewRecorder()
	if !h.ServeOperation(setRec2, setReq, setOp, setValues) {
		t.Fatal("SetTopicAttributes DisplayName")
	}
	getOp := contracts.QueryOperation{Name: "GetTopicAttributes", EndpointPrefix: "sns", APIVersion: contracts.SNSAPIVersion}
	getValues := url.Values{
		"Action":   {"GetTopicAttributes"},
		"Version":  {contracts.SNSAPIVersion},
		"TopicArn": {topicARN},
	}
	getReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(getValues.Encode()))
	getReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	getRec := httptest.NewRecorder()
	if !h.ServeOperation(getRec, getReq, getOp, getValues) {
		t.Fatal("GetTopicAttributes")
	}
	body := getRec.Body.String()
	if !strings.Contains(body, "<key>DisplayName</key>") || !strings.Contains(body, "My alarm topic") {
		t.Fatalf("missing DisplayName in get: %s", body)
	}
}

func TestSNS_createPublishList(t *testing.T) {
	t.Parallel()
	h, store := testHandler(t)
	ctx := context.Background()

	createOp := contracts.QueryOperation{Name: "CreateTopic", EndpointPrefix: "sns", APIVersion: contracts.SNSAPIVersion}
	createValues := url.Values{
		"Action":  {"CreateTopic"},
		"Version": {contracts.SNSAPIVersion},
		"Name":    {"demo"},
	}
	createReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(createValues.Encode()))
	createReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	createRec := httptest.NewRecorder()
	if !h.ServeOperation(createRec, createReq, createOp, createValues) {
		t.Fatal("expected CreateTopic handled")
	}
	body := createRec.Body.String()
	if !strings.Contains(body, "arn:aws:sns:us-east-1:000000000000:demo") {
		t.Fatalf("unexpected create body: %s", body)
	}

	topicARN := sns.TopicARN("us-east-1", "000000000000", "demo")
	publishOp := contracts.QueryOperation{Name: "Publish", EndpointPrefix: "sns", APIVersion: contracts.SNSAPIVersion}
	publishValues := url.Values{
		"Action":    {"Publish"},
		"Version":   {contracts.SNSAPIVersion},
		"TopicArn":  {topicARN},
		"Message":   {`{"hello":"world"}`},
		"Subject":   {"demo-subject"},
	}
	publishReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(publishValues.Encode()))
	publishReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	publishRec := httptest.NewRecorder()
	if !h.ServeOperation(publishRec, publishReq, publishOp, publishValues) {
		t.Fatal("expected Publish handled")
	}

	msgs, err := store.ListMessagesByTopicARN(ctx, topicARN)
	if err != nil {
		t.Fatalf("ListMessagesByTopicARN: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("expected 1 message, got %d", len(msgs))
	}
	if msgs[0].Subject != "demo-subject" {
		t.Fatalf("unexpected subject: %q", msgs[0].Subject)
	}
}
