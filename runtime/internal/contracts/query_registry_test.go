package contracts_test

import (
	"testing"

	"github.com/simulith/simulith/runtime/internal/contracts"
)

func TestDefaultQueryRegistry_loadsSQS(t *testing.T) {
	t.Parallel()

	reg, err := contracts.DefaultQueryRegistry()
	if err != nil {
		t.Fatalf("DefaultQueryRegistry: %v", err)
	}
	if reg.OperationCount() < 10 {
		t.Fatalf("expected many SQS operations, got %d", reg.OperationCount())
	}
	op, ok := reg.Lookup("CreateQueue")
	if !ok {
		t.Fatal("CreateQueue not indexed")
	}
	if op.EndpointPrefix != "sqs" || op.Name != "CreateQueue" {
		t.Fatalf("unexpected op: %+v", op)
	}

	op, ok = reg.Lookup("AmazonSQS.CreateQueue")
	if !ok {
		t.Fatal("AmazonSQS.CreateQueue not indexed via service prefix fallback")
	}
	if op.Name != "CreateQueue" {
		t.Fatalf("unexpected prefixed op: %+v", op)
	}

	stsOp, ok := reg.Lookup("GetCallerIdentity")
	if !ok {
		t.Fatal("GetCallerIdentity not indexed")
	}
	if stsOp.EndpointPrefix != "sts" || stsOp.APIVersion != contracts.STSAPIVersion {
		t.Fatalf("unexpected STS op: %+v", stsOp)
	}

	cfnOp, ok := reg.Lookup("ValidateTemplate")
	if !ok {
		t.Fatal("ValidateTemplate not indexed")
	}
	if cfnOp.EndpointPrefix != "cloudformation" || cfnOp.APIVersion != contracts.CFNAPIVersion {
		t.Fatalf("unexpected CFN ValidateTemplate op: %+v", cfnOp)
	}
}
