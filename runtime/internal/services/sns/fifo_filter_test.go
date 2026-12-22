package sns_test

import (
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

func TestSNS_fifoPublishDedupAndFilter(t *testing.T) {
	t.Parallel()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h := sns.NewHandler(store, "us-east-1", "")

	createOp := contracts.QueryOperation{Name: "CreateTopic", EndpointPrefix: "sns", APIVersion: contracts.SNSAPIVersion}
	bad := url.Values{
		"Action":  {"CreateTopic"},
		"Version": {contracts.SNSAPIVersion},
		"Name":    {"orders.fifo"},
	}
	if body := callSNS(t, h, createOp, bad); !strings.Contains(body, "InvalidParameter") {
		t.Fatalf("fifo name without attribute: %s", body)
	}

	okCreate := url.Values{
		"Action":                   {"CreateTopic"},
		"Version":                  {contracts.SNSAPIVersion},
		"Name":                     {"orders.fifo"},
		"Attributes.entry.1.key":   {"FifoTopic"},
		"Attributes.entry.1.value": {"true"},
		"Attributes.entry.2.key":   {"ContentBasedDeduplication"},
		"Attributes.entry.2.value": {"true"},
	}
	if body := callSNS(t, h, createOp, okCreate); !strings.Contains(body, "orders.fifo") {
		t.Fatalf("create fifo: %s", body)
	}

	topicARN := sns.TopicARN("us-east-1", "000000000000", "orders.fifo")
	getOp := contracts.QueryOperation{Name: "GetTopicAttributes", EndpointPrefix: "sns", APIVersion: contracts.SNSAPIVersion}
	getBody := callSNS(t, h, getOp, url.Values{
		"Action":   {"GetTopicAttributes"},
		"Version":  {contracts.SNSAPIVersion},
		"TopicArn": {topicARN},
	})
	if !strings.Contains(getBody, "FifoTopic") || !strings.Contains(getBody, ">true<") {
		t.Fatalf("fifo attributes: %s", getBody)
	}

	publishOp := contracts.QueryOperation{Name: "Publish", EndpointPrefix: "sns", APIVersion: contracts.SNSAPIVersion}
	missing := callSNS(t, h, publishOp, url.Values{
		"Action":   {"Publish"},
		"Version":  {contracts.SNSAPIVersion},
		"TopicArn": {topicARN},
		"Message":  {"hello"},
	})
	if !strings.Contains(missing, "MessageGroupId") {
		t.Fatalf("missing group: %s", missing)
	}

	first := callSNS(t, h, publishOp, url.Values{
		"Action":         {"Publish"},
		"Version":        {contracts.SNSAPIVersion},
		"TopicArn":       {topicARN},
		"Message":        {"hello"},
		"MessageGroupId": {"g1"},
	})
	if !strings.Contains(first, "<MessageId>") {
		t.Fatalf("content dedup publish: %s", first)
	}
	second := callSNS(t, h, publishOp, url.Values{
		"Action":         {"Publish"},
		"Version":        {contracts.SNSAPIVersion},
		"TopicArn":       {topicARN},
		"Message":        {"hello"},
		"MessageGroupId": {"g1"},
	})
	if messageID(first) == "" || messageID(first) != messageID(second) {
		t.Fatalf("dedup ids %q vs %q", messageID(first), messageID(second))
	}

	stdARN := sns.TopicARN("us-east-1", "000000000000", "events")
	_ = callSNS(t, h, createOp, url.Values{
		"Action":  {"CreateTopic"},
		"Version": {contracts.SNSAPIVersion},
		"Name":    {"events"},
	})
	queueName := "sns-filter-q"
	if err := store.PutQueue(t.Context(), queueName, "http://localhost:4566/000000000000/"+queueName, []byte("{}")); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	queueARN := "arn:aws:sqs:us-east-1:000000000000:" + queueName
	subOp := contracts.QueryOperation{Name: "Subscribe", EndpointPrefix: "sns", APIVersion: contracts.SNSAPIVersion}
	subBody := callSNS(t, h, subOp, url.Values{
		"Action":                   {"Subscribe"},
		"Version":                  {contracts.SNSAPIVersion},
		"TopicArn":                 {stdARN},
		"Protocol":                 {"sqs"},
		"Endpoint":                 {queueARN},
		"Attributes.entry.1.key":   {"FilterPolicy"},
		"Attributes.entry.1.value": {`{"event":["created"]}`},
	})
	if !strings.Contains(subBody, "SubscriptionArn") {
		t.Fatalf("subscribe filter: %s", subBody)
	}
	h.SQS = store
	_ = callSNS(t, h, publishOp, url.Values{
		"Action":                         {"Publish"},
		"Version":                        {contracts.SNSAPIVersion},
		"TopicArn":                       {stdARN},
		"Message":                        {"skip"},
		"MessageAttributes.entry.1.Name": {"event"},
		"MessageAttributes.entry.1.Value.DataType":    {"String"},
		"MessageAttributes.entry.1.Value.StringValue": {"deleted"},
	})
	_ = callSNS(t, h, publishOp, url.Values{
		"Action":                         {"Publish"},
		"Version":                        {contracts.SNSAPIVersion},
		"TopicArn":                       {stdARN},
		"Message":                        {"keep"},
		"MessageAttributes.entry.1.Name": {"event"},
		"MessageAttributes.entry.1.Value.DataType":    {"String"},
		"MessageAttributes.entry.1.Value.StringValue": {"created"},
	})
	msgs, err := store.ReceiveMessages(t.Context(), queueName, 10, 0, false)
	if err != nil {
		t.Fatalf("ReceiveMessages: %v", err)
	}
	if len(msgs) != 1 || !strings.Contains(msgs[0].Body, "keep") {
		t.Fatalf("filtered fan-out: %+v", msgs)
	}
}

func callSNS(t *testing.T, h *sns.Handler, op contracts.QueryOperation, values url.Values) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, req, op, values) {
		t.Fatalf("%s not handled", op.Name)
	}
	return rec.Body.String()
}

func messageID(body string) string {
	const open = "<MessageId>"
	const closeTag = "</MessageId>"
	i := strings.Index(body, open)
	if i < 0 {
		return ""
	}
	rest := body[i+len(open):]
	j := strings.Index(rest, closeTag)
	if j < 0 {
		return ""
	}
	return rest[:j]
}
