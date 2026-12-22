package dynamodb

import (
	"encoding/json"
	"testing"
)

func TestValidateAttributeValue_allTypes(t *testing.T) {
	t.Parallel()

	scalars := []string{
		`{"S":"hello"}`,
		`{"N":"42"}`,
		`{"B":"dGVzdA=="}`,
		`{"BOOL":true}`,
		`{"NULL":true}`,
		`{"SS":["a","b"]}`,
		`{"NS":["1","2"]}`,
		`{"BS":["YQ==","Yg=="]}`,
		`{"M":{"Name":{"S":"Joe"},"Scores":{"L":[{"N":"1"},{"N":"2"}]}}}`,
		`{"L":[{"S":"x"},{"BOOL":false}]}`,
	}
	for _, raw := range scalars {
		if err := validateAttributeValue(json.RawMessage(raw), false); err != nil {
			t.Fatalf("raw %s: %v", raw, err)
		}
	}
}

func TestValidateAttributeValue_emptyKeyStringRejected(t *testing.T) {
	t.Parallel()

	if err := validateAttributeValue(json.RawMessage(`{"S":""}`), true); err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateAttributeValue_setKeyRejected(t *testing.T) {
	t.Parallel()

	if err := validateAttributeValue(json.RawMessage(`{"SS":["a"]}`), true); err == nil {
		t.Fatal("expected error")
	}
}

func TestCanonicalItemKey_stableOrdering(t *testing.T) {
	t.Parallel()

	key := map[string]json.RawMessage{
		"CustomerId": json.RawMessage(`{"S":"c1"}`),
		"OrderId":    json.RawMessage(`{"N":"99"}`),
	}
	got, err := canonicalItemKey(key, []string{"CustomerId", "OrderId"})
	if err != nil {
		t.Fatalf("canonicalItemKey: %v", err)
	}
	want := `{"CustomerId":{"S":"c1"},"OrderId":{"N":"99"}}`
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestValidatePutItemInput_hashKeyTable(t *testing.T) {
	t.Parallel()

	desc := TableDescription{
		KeySchema:            []KeySchemaElement{{AttributeName: "Artist", KeyType: "HASH"}},
		AttributeDefinitions: []AttributeDefinition{{AttributeName: "Artist", AttributeType: "S"}},
	}
	input := PutItemInput{
		TableName: "Music",
		Item: map[string]json.RawMessage{
			"Artist":     json.RawMessage(`{"S":"Acme"}`),
			"AlbumTitle": json.RawMessage(`{"S":"Greatest Hits"}`),
		},
	}
	key, raw, err := validatePutItemInput(input, desc)
	if err != nil {
		t.Fatalf("validatePutItemInput: %v", err)
	}
	if key != `{"Artist":{"S":"Acme"}}` {
		t.Fatalf("key: got %q", key)
	}
	var item map[string]json.RawMessage
	if err := json.Unmarshal(raw, &item); err != nil {
		t.Fatalf("unmarshal item: %v", err)
	}
	if _, ok := item["AlbumTitle"]; !ok {
		t.Fatal("expected AlbumTitle in stored item")
	}
}
