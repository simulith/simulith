package sns_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/services/sns"
)

func TestSNS_subscribeListUnsubscribe(t *testing.T) {
	t.Parallel()
	h, _ := testHandler(t)
	ctx := context.Background()
	topicARN := sns.TopicARN("us-east-1", "000000000000", "sub-demo")

	createOp := contracts.QueryOperation{Name: "CreateTopic", EndpointPrefix: "sns", APIVersion: contracts.SNSAPIVersion}
	createValues := url.Values{"Action": {"CreateTopic"}, "Version": {contracts.SNSAPIVersion}, "Name": {"sub-demo"}}
	createReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(createValues.Encode()))
	createReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	createRec := httptest.NewRecorder()
	if !h.ServeOperation(createRec, createReq, createOp, createValues) {
		t.Fatal("CreateTopic")
	}

	queueARN := "arn:aws:sqs:us-east-1:000000000000:q1"
	subOp := contracts.QueryOperation{Name: "Subscribe", EndpointPrefix: "sns", APIVersion: contracts.SNSAPIVersion}
	subValues := url.Values{
		"Action":   {"Subscribe"},
		"Version":  {contracts.SNSAPIVersion},
		"TopicArn": {topicARN},
		"Protocol": {"sqs"},
		"Endpoint": {queueARN},
	}
	subReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(subValues.Encode()))
	subReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	subRec := httptest.NewRecorder()
	if !h.ServeOperation(subRec, subReq, subOp, subValues) {
		t.Fatal("Subscribe")
	}
	subBody := subRec.Body.String()
	if !strings.Contains(subBody, "SubscriptionArn") || !strings.Contains(subBody, topicARN) {
		t.Fatalf("subscribe body: %s", subBody)
	}

	listOp := contracts.QueryOperation{Name: "ListSubscriptionsByTopic", EndpointPrefix: "sns", APIVersion: contracts.SNSAPIVersion}
	listValues := url.Values{"Action": {"ListSubscriptionsByTopic"}, "Version": {contracts.SNSAPIVersion}, "TopicArn": {topicARN}}
	listReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(listValues.Encode()))
	listReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	listRec := httptest.NewRecorder()
	if !h.ServeOperation(listRec, listReq, listOp, listValues) {
		t.Fatal("ListSubscriptionsByTopic")
	}
	if !strings.Contains(listRec.Body.String(), queueARN) {
		t.Fatalf("list body: %s", listRec.Body.String())
	}

	subs, err := h.Store.ListSubscriptionsByTopicARN(ctx, topicARN)
	if err != nil || len(subs) != 1 {
		t.Fatalf("subs: %v err=%v", subs, err)
	}
	subARN := subs[0].SubscriptionARN

	getOp := contracts.QueryOperation{Name: "GetSubscriptionAttributes", EndpointPrefix: "sns", APIVersion: contracts.SNSAPIVersion}
	getValues := url.Values{"Action": {"GetSubscriptionAttributes"}, "Version": {contracts.SNSAPIVersion}, "SubscriptionArn": {subARN}}
	getReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(getValues.Encode()))
	getReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	getRec := httptest.NewRecorder()
	if !h.ServeOperation(getRec, getReq, getOp, getValues) {
		t.Fatal("GetSubscriptionAttributes")
	}
	if !strings.Contains(getRec.Body.String(), "PendingConfirmation") || !strings.Contains(getRec.Body.String(), "false") {
		t.Fatalf("get sub attrs: %s", getRec.Body.String())
	}

	unsubOp := contracts.QueryOperation{Name: "Unsubscribe", EndpointPrefix: "sns", APIVersion: contracts.SNSAPIVersion}
	unsubValues := url.Values{"Action": {"Unsubscribe"}, "Version": {contracts.SNSAPIVersion}, "SubscriptionArn": {subARN}}
	unsubReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(unsubValues.Encode()))
	unsubReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	unsubRec := httptest.NewRecorder()
	if !h.ServeOperation(unsubRec, unsubReq, unsubOp, unsubValues) {
		t.Fatal("Unsubscribe")
	}
	subs, err = h.Store.ListSubscriptionsByTopicARN(ctx, topicARN)
	if err != nil || len(subs) != 0 {
		t.Fatalf("after unsubscribe subs=%v err=%v", subs, err)
	}
}
