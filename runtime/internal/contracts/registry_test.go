package contracts

import (
	"testing"
)

func TestLoadRegistry_embeddedModels(t *testing.T) {
	t.Parallel()

	reg, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	if reg.OperationCount() == 0 {
		t.Fatal("expected operations from embedded models")
	}

	cases := []string{
		"DynamoDB_20120810.PutItem",
		"DynamoDB_20120810.DescribeTable",
		"AmazonSSM.GetParameter",
		"AmazonSSM.GetParameters",
		"AmazonSSM.GetParametersByPath",
		"AmazonSSM.DescribeParameters",
		"AmazonSSM.ListTagsForResource",
		"AmazonSSM.PutParameter",
		"AmazonSSM.DeleteParameter",
		"AmazonSSM.DeleteParameters",
		"AmazonSQS.CreateQueue",
		"AmazonSQS.SendMessage",
	}
	for _, target := range cases {
		op, ok := reg.Lookup(target)
		if !ok {
			t.Fatalf("expected target %q in registry", target)
		}
		if op.Target != target {
			t.Fatalf("target mismatch: got %q", op.Target)
		}
	}
}

func TestParseSmithyModel_dynamoDBProtocol(t *testing.T) {
	t.Parallel()

	ops, err := parseSmithyModel(dynamoDBModel)
	if err != nil {
		t.Fatalf("parseSmithyModel: %v", err)
	}
	if len(ops) == 0 {
		t.Fatal("expected dynamodb operations")
	}

	var putItem *Operation
	for i := range ops {
		if ops[i].Name == "PutItem" {
			putItem = &ops[i]
			break
		}
	}
	if putItem == nil {
		t.Fatal("PutItem not found")
	}
	if putItem.Target != "DynamoDB_20120810.PutItem" {
		t.Fatalf("unexpected target %q", putItem.Target)
	}
	if putItem.Protocol != JSONProtocol10 {
		t.Fatalf("expected awsJson1_0, got %v", putItem.Protocol)
	}
	if putItem.EndpointPrefix != "dynamodb" {
		t.Fatalf("expected endpointPrefix dynamodb, got %q", putItem.EndpointPrefix)
	}
}

func TestParseMediaType(t *testing.T) {
	t.Parallel()

	if got := ParseMediaType(MediaTypeJSON10); got != JSONProtocol10 {
		t.Fatalf("expected JSON10, got %v", got)
	}
	if got := ParseMediaType(MediaTypeJSON11); got != JSONProtocol11 {
		t.Fatalf("expected JSON11, got %v", got)
	}
	if got := ParseMediaType("application/json"); got != JSONProtocolUnknown {
		t.Fatalf("expected unknown, got %v", got)
	}
	if got := ParseMediaType("application/x-amz-json-1.0; charset=utf-8"); got != JSONProtocol10 {
		t.Fatalf("expected JSON10 with charset param, got %v", got)
	}
	if got := ParseMediaType("application/x-amz-json-1.1; charset=UTF-8"); got != JSONProtocol11 {
		t.Fatalf("expected JSON11 with charset param, got %v", got)
	}
	if got := ParseMediaType("  application/x-amz-json-1.0 ; charset=utf-8  "); got != JSONProtocol10 {
		t.Fatalf("expected JSON10 with surrounding whitespace, got %v", got)
	}
}
