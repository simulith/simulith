package dynamodb

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// DeleteItemInput is the AWS DeleteItem request body subset.
type DeleteItemInput struct {
	TableName                 string                     `json:"TableName"`
	Key                       map[string]json.RawMessage `json:"Key"`
	ConditionExpression       string                     `json:"ConditionExpression,omitempty"`
	ExpressionAttributeNames  map[string]string          `json:"ExpressionAttributeNames,omitempty"`
	ExpressionAttributeValues map[string]json.RawMessage `json:"ExpressionAttributeValues,omitempty"`
	ReturnValues              string                     `json:"ReturnValues,omitempty"`
	Expected                  map[string]any             `json:"Expected,omitempty"`
}

func parseDeleteItemInput(body []byte) (DeleteItemInput, error) {
	var input DeleteItemInput
	if err := json.Unmarshal(body, &input); err != nil {
		return DeleteItemInput{}, fmt.Errorf("invalid DeleteItem request")
	}
	return input, nil
}

func (h *Handler) executeDeleteItem(input DeleteItemInput, desc TableDescription) (map[string]any, error) {
	tableName := normalizeTableName(input.TableName)
	if tableName == "" {
		return nil, fmt.Errorf("TableName is required")
	}
	if len(input.Key) == 0 {
		return nil, fmt.Errorf("Key is required")
	}
	if len(input.Expected) > 0 {
		return nil, fmt.Errorf("Expected is not supported")
	}

	getInput := GetItemInput{TableName: input.TableName, Key: input.Key}
	itemKey, err := validateGetItemKey(getInput, desc)
	if err != nil {
		return nil, err
	}

	existing, found, err := h.loadItemAttrs(tableName, itemKey)
	if err != nil {
		return nil, err
	}

	if err := checkWriteCondition(
		input.ConditionExpression,
		input.ExpressionAttributeNames,
		input.ExpressionAttributeValues,
		existing,
	); err != nil {
		return nil, err
	}

	before := cloneAttrMap(existing)
	if found {
		if err := h.Store.DeleteItem(context.Background(), tableName, itemKey); err != nil {
			return nil, fmt.Errorf("failed to delete item")
		}
		if err := h.emitStreamRecord(desc, "REMOVE", before, true, nil); err != nil {
			return nil, fmt.Errorf("failed to append stream record")
		}
	}

	out := map[string]any{}
	if strings.TrimSpace(input.ReturnValues) == "ALL_OLD" && found {
		out["Attributes"] = rawMessageMapToAny(before)
	}
	return out, nil
}
