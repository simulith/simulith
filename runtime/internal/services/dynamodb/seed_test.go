package dynamodb_test

import (
	"encoding/json"
	"testing"

	"github.com/simulith/simulith/runtime/internal/services/dynamodb"
)

func TestPrepareTableStorageJSON_createTableShape(t *testing.T) {
	t.Parallel()

	raw := json.RawMessage(`{
		"TableName":"Demo",
		"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],
		"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}],
		"BillingMode":"PAY_PER_REQUEST"
	}`)
	stored, err := dynamodb.PrepareTableStorageJSON(raw, "us-east-1")
	if err != nil {
		t.Fatalf("PrepareTableStorageJSON: %v", err)
	}
	item := map[string]json.RawMessage{
		"Id": json.RawMessage(`{"S":"1"}`),
	}
	key, err := dynamodb.ItemStorageKey(stored, item)
	if err != nil {
		t.Fatalf("ItemStorageKey: %v", err)
	}
	if key == "" {
		t.Fatal("expected non-empty key")
	}
}
