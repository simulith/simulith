package compare_test

import (
	"testing"

	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

func TestEqualSQS_normalizesQueueURL(t *testing.T) {
	t.Parallel()

	aws := []byte(`{"QueueUrl":"https://sqs.us-east-1.amazonaws.com/123456789012/simulith-verify-1-create-url"}`)
	sim := []byte(`{"QueueUrl":"http://127.0.0.1:4566/000000000000/simulith-verify-1-create-url"}`)
	ok, diff := compare.EqualSQS(aws, sim)
	if !ok {
		t.Fatalf("expected equal after normalize, diff:\n%s", diff)
	}
}

func TestEqualSQS_ignoresReceiptHandle(t *testing.T) {
	t.Parallel()

	aws := []byte(`{"Messages":[{"Body":"hello","ReceiptHandle":"aws-handle","MessageId":"1"}]}`)
	sim := []byte(`{"Messages":[{"Body":"hello","ReceiptHandle":"sim-handle","MessageId":"2"}]}`)
	ok, diff := compare.EqualSQS(aws, sim)
	if !ok {
		t.Fatalf("expected equal after ignore keys, diff:\n%s", diff)
	}
}
