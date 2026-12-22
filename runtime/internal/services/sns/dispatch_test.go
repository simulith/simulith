package sns_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/services/sns"
	"github.com/simulith/simulith/runtime/internal/state"
)

type recordingLambda struct {
	mu     sync.Mutex
	calls  []lambdaCall
}

type lambdaCall struct {
	function string
	event    []byte
}

func (r *recordingLambda) InvokeAsync(_ context.Context, functionName string, event []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, lambdaCall{function: functionName, event: append([]byte(nil), event...)})
}

func TestPublish_fanOutSQSAndLambda(t *testing.T) {
	t.Parallel()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()

	const region = "us-east-1"
	const account = "000000000000"
	topicARN := sns.TopicARN(region, account, "events")
	if err := store.CreateTopic(ctx, "events", topicARN, "2026-01-01T00:00:00Z"); err != nil {
		t.Fatalf("CreateTopic: %v", err)
	}
	queueName := "sns-target"
	queueURL := "http://localhost:4566/000000000000/" + queueName
	if err := store.PutQueue(ctx, queueName, queueURL, []byte("{}")); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	queueARN := "arn:aws:sqs:" + region + ":" + account + ":" + queueName
	lambdaARN := "arn:aws:lambda:" + region + ":" + account + ":function:echo-fn"

	subLambda := state.StoredSNSSubscription{
		SubscriptionARN: topicARN + ":sub1",
		TopicARN:        topicARN,
		Protocol:        "lambda",
		Endpoint:        lambdaARN,
		Owner:           account,
		CreatedAt:       "2026-01-01T00:00:00Z",
	}
	subSQS := state.StoredSNSSubscription{
		SubscriptionARN: topicARN + ":sub2",
		TopicARN:        topicARN,
		Protocol:        "sqs",
		Endpoint:        queueARN,
		Owner:           account,
		CreatedAt:       "2026-01-01T00:00:00Z",
	}
	if err := store.CreateSubscription(ctx, subLambda); err != nil {
		t.Fatalf("CreateSubscription lambda: %v", err)
	}
	if err := store.CreateSubscription(ctx, subSQS); err != nil {
		t.Fatalf("CreateSubscription sqs: %v", err)
	}

	rec := &recordingLambda{}
	h := sns.NewHandler(store, region, account)
	h.SQS = store
	h.Lambda = rec

	if _, err := h.PublishToTopicARN(ctx, topicARN, "subj", `{"k":"v"}`); err != nil {
		t.Fatalf("PublishToTopicARN: %v", err)
	}

	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.calls) != 1 {
		t.Fatalf("lambda calls = %d, want 1", len(rec.calls))
	}
	if rec.calls[0].function != lambdaARN {
		t.Fatalf("lambda target = %q", rec.calls[0].function)
	}
	var lambdaEvent struct {
		Records []struct {
			Sns struct {
				Message string `json:"Message"`
			} `json:"Sns"`
		} `json:"Records"`
	}
	if err := json.Unmarshal(rec.calls[0].event, &lambdaEvent); err != nil {
		t.Fatalf("lambda event: %v", err)
	}
	if len(lambdaEvent.Records) != 1 || lambdaEvent.Records[0].Sns.Message != `{"k":"v"}` {
		t.Fatalf("unexpected lambda event: %s", rec.calls[0].event)
	}

	msgs, err := store.ReceiveMessages(ctx, queueName, 10, 0, false)
	if err != nil {
		t.Fatalf("ReceiveMessages: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("sqs messages = %d, want 1", len(msgs))
	}
	var sqsBody struct {
		Type    string `json:"Type"`
		Message string `json:"Message"`
	}
	if err := json.Unmarshal([]byte(msgs[0].Body), &sqsBody); err != nil {
		t.Fatalf("sqs body: %v", err)
	}
	if sqsBody.Type != "Notification" || sqsBody.Message != `{"k":"v"}` {
		t.Fatalf("unexpected sqs body: %s", msgs[0].Body)
	}
}
