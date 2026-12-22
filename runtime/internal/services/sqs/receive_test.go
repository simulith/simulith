package sqs_test

import (
	"net/url"
	"testing"

	"github.com/simulith/simulith/runtime/internal/services/sqs"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestParseReceiptHandle(t *testing.T) {
	t.Parallel()
	id, count, ok := sqs.ParseReceiptHandle("simulith:msg-1:2:abcd1234")
	if !ok || id != "msg-1" || count != 2 {
		t.Fatalf("parse failed: ok=%v id=%q count=%d", ok, id, count)
	}
}

func TestParseVisibilityTimeout_default(t *testing.T) {
	t.Parallel()
	n, err := sqs.ParseVisibilityTimeout("")
	if err != nil || n != 30 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestParseMaxNumberOfMessages(t *testing.T) {
	t.Parallel()
	n, err := sqs.ParseMaxNumberOfMessages("3")
	if err != nil || n != 3 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestParseWaitTimeSeconds_valid(t *testing.T) {
	t.Parallel()
	n, err := sqs.ParseWaitTimeSeconds("5")
	if err != nil || n != 5 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestParseWaitTimeSeconds_invalid(t *testing.T) {
	t.Parallel()
	if _, err := sqs.ParseWaitTimeSeconds("21"); err == nil {
		t.Fatal("expected error for WaitTimeSeconds > 20")
	}
}

func TestResolveEffectiveWaitSeconds_requestOverride(t *testing.T) {
	t.Parallel()
	q := &state.StoredQueue{Attributes: []byte(`{"ReceiveMessageWaitTimeSeconds":"10"}`)}
	values := url.Values{"WaitTimeSeconds": {"3"}}
	got, err := sqs.ResolveEffectiveWaitSeconds(values, q)
	if err != nil || got != 3 {
		t.Fatalf("got=%d err=%v", got, err)
	}
}

func TestResolveEffectiveWaitSeconds_queueDefault(t *testing.T) {
	t.Parallel()
	q := &state.StoredQueue{Attributes: []byte(`{"ReceiveMessageWaitTimeSeconds":"8"}`)}
	got, err := sqs.ResolveEffectiveWaitSeconds(url.Values{}, q)
	if err != nil || got != 8 {
		t.Fatalf("got=%d err=%v", got, err)
	}
}

func TestResolveEffectiveWaitSeconds_explicitZeroShortPoll(t *testing.T) {
	t.Parallel()
	q := &state.StoredQueue{Attributes: []byte(`{"ReceiveMessageWaitTimeSeconds":"10"}`)}
	values := url.Values{"WaitTimeSeconds": {"0"}}
	got, err := sqs.ResolveEffectiveWaitSeconds(values, q)
	if err != nil || got != 0 {
		t.Fatalf("got=%d err=%v", got, err)
	}
}
