package dynamodb

import "testing"

func TestResolveIndex_GSI(t *testing.T) {
	t.Parallel()

	desc := TableDescription{
		GlobalSecondaryIndexes: []GlobalSecondaryIndex{{
			IndexName: "groupId-cognito_sub-index",
			KeySchema: []KeySchemaElement{
				{AttributeName: "groupId", KeyType: "HASH"},
				{AttributeName: "cognito_sub", KeyType: "RANGE"},
			},
		}},
	}
	idx, err := resolveIndex(desc, "groupId-cognito_sub-index")
	if err != nil {
		t.Fatalf("resolveIndex: %v", err)
	}
	if idx.indexName != "groupId-cognito_sub-index" {
		t.Fatalf("indexName: got %q", idx.indexName)
	}
}

func TestResolveIndex_LSI(t *testing.T) {
	t.Parallel()

	desc := TableDescription{
		LocalSecondaryIndexes: []LocalSecondaryIndex{{
			IndexName: "CustomerId-Status-index",
			KeySchema: []KeySchemaElement{
				{AttributeName: "CustomerId", KeyType: "HASH"},
				{AttributeName: "Status", KeyType: "RANGE"},
			},
		}},
	}
	idx, err := resolveIndex(desc, "CustomerId-Status-index")
	if err != nil {
		t.Fatalf("resolveIndex: %v", err)
	}
	if len(idx.keySchema) != 2 {
		t.Fatalf("keySchema len: got %d", len(idx.keySchema))
	}
}

func TestResolveIndex_unknown(t *testing.T) {
	t.Parallel()

	_, err := resolveIndex(TableDescription{}, "missing-index")
	if err == nil {
		t.Fatal("expected error for unknown index")
	}
}
