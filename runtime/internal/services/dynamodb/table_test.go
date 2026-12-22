package dynamodb_test

import (
	"testing"

	"github.com/simulith/simulith/runtime/internal/services/dynamodb"
)

func TestValidateCreateTableInput_hashKey(t *testing.T) {
	t.Parallel()

	input := dynamodb.CreateTableInput{
		TableName: "T",
		KeySchema: []dynamodb.KeySchemaElement{
			{AttributeName: "K", KeyType: "HASH"},
		},
		AttributeDefinitions: []dynamodb.AttributeDefinition{
			{AttributeName: "K", AttributeType: "S"},
		},
	}
	if err := dynamodb.ValidateCreateTableInput(input); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateCreateTableInput_missingAttributeForKey(t *testing.T) {
	t.Parallel()

	input := dynamodb.CreateTableInput{
		TableName: "T",
		KeySchema: []dynamodb.KeySchemaElement{
			{AttributeName: "K", KeyType: "HASH"},
		},
		AttributeDefinitions: []dynamodb.AttributeDefinition{},
	}
	if err := dynamodb.ValidateCreateTableInput(input); err == nil {
		t.Fatal("expected validation error")
	}
}
