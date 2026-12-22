package sqs

import (
	"encoding/json"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestParseStoredRedrivePolicy_escapedJSON(t *testing.T) {
	t.Parallel()

	raw := []byte(`{"RedrivePolicy":"{\"deadLetterTargetArn\":\"arn:aws:sqs:us-east-1:000000000000:dlq-debug-dlq\",\"maxReceiveCount\":3}"}`)
	policy, ok := parseStoredRedrivePolicy(raw)
	if !ok {
		t.Fatal("parseStoredRedrivePolicy returned false")
	}
	want := "arn:aws:sqs:us-east-1:000000000000:dlq-debug-dlq"
	if policy.DeadLetterTargetArn != want {
		t.Fatalf("DeadLetterTargetArn = %q want %q", policy.DeadLetterTargetArn, want)
	}
	if policy.MaxReceiveCount != 3 {
		t.Fatalf("MaxReceiveCount = %d want 3", policy.MaxReceiveCount)
	}
}

func TestDeadLetterSourceQueueURLs_sdkRedrivePolicy(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := t.Context()
	srcURL := "http://127.0.0.1:55791/000000000000/dlq-debug-src"
	dlqURL := "http://127.0.0.1:55791/000000000000/dlq-debug-dlq"
	policy := `{"deadLetterTargetArn":"arn:aws:sqs:us-east-1:000000000000:dlq-debug-dlq","maxReceiveCount":3}`
	attrsJSON, err := json.Marshal(map[string]string{"RedrivePolicy": policy})
	if err != nil {
		t.Fatalf("marshal attrs: %v", err)
	}
	if err := store.PutQueue(ctx, "dlq-debug-src", srcURL, attrsJSON); err != nil {
		t.Fatalf("PutQueue src: %v", err)
	}
	if err := store.PutQueue(ctx, "dlq-debug-dlq", dlqURL, nil); err != nil {
		t.Fatalf("PutQueue dlq: %v", err)
	}

	h := NewHandler(store, "us-east-1", "")
	urls, err := h.deadLetterSourceQueueURLs(ctx, "arn:aws:sqs:us-east-1:000000000000:dlq-debug-dlq")
	if err != nil {
		t.Fatalf("deadLetterSourceQueueURLs: %v", err)
	}
	if len(urls) != 1 || urls[0] != srcURL {
		t.Fatalf("urls = %v want [%s]", urls, srcURL)
	}
}
