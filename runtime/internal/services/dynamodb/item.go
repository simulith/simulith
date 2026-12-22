package dynamodb

import (
	"encoding/json"
	"fmt"
)

// PutItemInput is the AWS PutItem request body subset.
type PutItemInput struct {
	TableName                 string                      `json:"TableName"`
	Item                      map[string]json.RawMessage  `json:"Item"`
	ConditionExpression       string                      `json:"ConditionExpression,omitempty"`
	ExpressionAttributeNames  map[string]string           `json:"ExpressionAttributeNames,omitempty"`
	ExpressionAttributeValues map[string]json.RawMessage  `json:"ExpressionAttributeValues,omitempty"`
}

// GetItemInput is the AWS GetItem request body subset.
type GetItemInput struct {
	TableName                string                     `json:"TableName"`
	Key                      map[string]json.RawMessage `json:"Key"`
	ProjectionExpression     string                     `json:"ProjectionExpression,omitempty"`
	ExpressionAttributeNames map[string]string          `json:"ExpressionAttributeNames,omitempty"`
}

func parsePutItemInput(body []byte) (PutItemInput, error) {
	var input PutItemInput
	if err := json.Unmarshal(body, &input); err != nil {
		return PutItemInput{}, fmt.Errorf("invalid PutItem request")
	}
	return input, nil
}

func parseGetItemInput(body []byte) (GetItemInput, error) {
	var input GetItemInput
	if err := json.Unmarshal(body, &input); err != nil {
		return GetItemInput{}, fmt.Errorf("invalid GetItem request")
	}
	return input, nil
}

func validatePutItemInput(input PutItemInput, desc TableDescription) (itemKey string, itemJSON []byte, err error) {
	name := normalizeTableName(input.TableName)
	if name == "" {
		return "", nil, fmt.Errorf("TableName is required")
	}
	if len(input.Item) == 0 {
		return "", nil, fmt.Errorf("Item is required")
	}

	keyNames, err := keyAttributeNames(desc.KeySchema)
	if err != nil {
		return "", nil, err
	}
	keySet := keyAttrSet(keyNames)

	if err := validateAttributeMap(input.Item, keySet); err != nil {
		return "", nil, err
	}
	if err := validateKeyTypes(input.Item, keyNames, desc.AttributeDefinitions); err != nil {
		return "", nil, err
	}

	itemKey, err = canonicalItemKey(input.Item, keyNames)
	if err != nil {
		return "", nil, err
	}

	itemJSON, err = json.Marshal(input.Item)
	if err != nil {
		return "", nil, fmt.Errorf("failed to serialize item")
	}
	return itemKey, itemJSON, nil
}

func validateGetItemKey(input GetItemInput, desc TableDescription) (itemKey string, err error) {
	name := normalizeTableName(input.TableName)
	if name == "" {
		return "", fmt.Errorf("TableName is required")
	}
	if len(input.Key) == 0 {
		return "", fmt.Errorf("Key is required")
	}

	keyNames, err := keyAttributeNames(desc.KeySchema)
	if err != nil {
		return "", err
	}
	keySet := keyAttrSet(keyNames)

	if err := validateAttributeMap(input.Key, keySet); err != nil {
		return "", err
	}
	if err := validateKeyTypes(input.Key, keyNames, desc.AttributeDefinitions); err != nil {
		return "", err
	}

	return canonicalItemKey(input.Key, keyNames)
}
