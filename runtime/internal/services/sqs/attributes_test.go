package sqs

import (
	"testing"

	"github.com/simulith/simulith/runtime/internal/state"
)

func TestBuildQueueArn(t *testing.T) {
	t.Parallel()
	got := BuildQueueArn("us-east-1", "123456789012", "my-queue")
	want := "arn:aws:sqs:us-east-1:123456789012:my-queue"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFilterQueueAttributes_All(t *testing.T) {
	t.Parallel()
	full := BuildQueueAttributes(&state.StoredQueue{Name: "q"}, state.QueueMessageCounts{}, "us-east-1", "")
	filtered := FilterQueueAttributes(full, []string{"All"})
	if _, ok := filtered["QueueArn"]; !ok {
		t.Fatalf("expected QueueArn in All filter, got %v", filtered)
	}
	if _, ok := filtered["VisibilityTimeout"]; !ok {
		t.Fatalf("expected VisibilityTimeout in All filter")
	}
}

func TestFilterQueueAttributes_subset(t *testing.T) {
	t.Parallel()
	full := BuildQueueAttributes(&state.StoredQueue{Name: "q"}, state.QueueMessageCounts{Available: 3}, "us-east-1", "")
	filtered := FilterQueueAttributes(full, []string{"QueueArn", "ApproximateNumberOfMessages", "Unknown"})
	if len(filtered) != 2 {
		t.Fatalf("got %v", filtered)
	}
	if filtered["ApproximateNumberOfMessages"] != "3" {
		t.Fatalf("count = %q", filtered["ApproximateNumberOfMessages"])
	}
}

func TestBuildQueueAttributes_storedOverlay(t *testing.T) {
	t.Parallel()
	q := &state.StoredQueue{
		Name:       "orders",
		Attributes: []byte(`{"VisibilityTimeout":"60","DelaySeconds":"5"}`),
		CreatedAt:  "2026-01-15 10:00:00",
	}
	attrs := BuildQueueAttributes(q, state.QueueMessageCounts{}, "eu-west-1", "111")
	if attrs["VisibilityTimeout"] != "60" {
		t.Fatalf("VisibilityTimeout = %q", attrs["VisibilityTimeout"])
	}
	if attrs["DelaySeconds"] != "5" {
		t.Fatalf("DelaySeconds = %q", attrs["DelaySeconds"])
	}
	if attrs["CreatedTimestamp"] == "0" {
		t.Fatalf("expected parsed CreatedTimestamp")
	}
}

func TestBuildQueueAttributes_lastModifiedFromUpdatedAt(t *testing.T) {
	t.Parallel()
	q := &state.StoredQueue{
		Name:      "q",
		CreatedAt: "2026-01-01 10:00:00",
		UpdatedAt: "2026-06-01 12:00:00",
	}
	attrs := BuildQueueAttributes(q, state.QueueMessageCounts{}, "us-east-1", "")
	if attrs["LastModifiedTimestamp"] == attrs["CreatedTimestamp"] {
		t.Fatalf("LastModified should differ from Created: %+v", attrs)
	}
}

func TestValidateRedrivePolicy_valid(t *testing.T) {
	t.Parallel()
	policy := `{"deadLetterTargetArn":"arn:aws:sqs:us-east-1:000000000000:dlq","maxReceiveCount":3}`
	if err := ValidateRedrivePolicy(policy); err != nil {
		t.Fatalf("ValidateRedrivePolicy: %v", err)
	}
}

func TestValidateRedrivePolicy_invalid(t *testing.T) {
	t.Parallel()
	if err := ValidateRedrivePolicy(`{"maxReceiveCount":1}`); err == nil {
		t.Fatal("expected error for missing arn")
	}
}

func TestAttributesMatchForCreate_emptyRequested(t *testing.T) {
	t.Parallel()
	match, err := AttributesMatchForCreate(nil, nil)
	if err != nil || !match {
		t.Fatalf("match=%v err=%v", match, err)
	}
}

func TestAttributesMatchForCreate_visibilityDefault(t *testing.T) {
	t.Parallel()
	match, err := AttributesMatchForCreate(
		map[string]string{"VisibilityTimeout": "30"},
		nil,
	)
	if err != nil || !match {
		t.Fatalf("match=%v err=%v", match, err)
	}
}

func TestAttributesMatchForCreate_mismatch(t *testing.T) {
	t.Parallel()
	stored := []byte(`{"VisibilityTimeout":"60"}`)
	match, err := AttributesMatchForCreate(
		map[string]string{"VisibilityTimeout": "90"},
		stored,
	)
	if err != nil || match {
		t.Fatalf("match=%v err=%v", match, err)
	}
}
