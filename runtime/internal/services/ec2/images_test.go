package ec2

import (
	"net/url"
	"strings"
	"testing"
)

func TestDescribeImages_by_id_and_owners(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	rec := ec2OK(t, h, "DescribeImages", url.Values{"ImageId.1": {"ami-0c02fb55956c7d316"}})
	if !strings.Contains(rec.Body.String(), "simulith-amazon-linux-2023") {
		t.Fatalf("by id: %s", rec.Body.String())
	}

	recAll := ec2OK(t, h, "DescribeImages", url.Values{
		"Owner.1":              {"amazon"},
		"Filter.1.Name":          {"architecture"},
		"Filter.1.Value.1":       {"x86_64"},
	})
	if !strings.Contains(recAll.Body.String(), "ami-0123456789abcdef0") {
		t.Fatalf("owners+filter: %s", recAll.Body.String())
	}

	recSynth := ec2OK(t, h, "DescribeImages", url.Values{"ImageId.1": {"ami-custom999"}})
	if !strings.Contains(recSynth.Body.String(), "ami-custom999") {
		t.Fatalf("synthetic: %s", recSynth.Body.String())
	}
}