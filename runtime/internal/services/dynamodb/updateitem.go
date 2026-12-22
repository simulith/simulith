package dynamodb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

// UpdateItemInput is the AWS UpdateItem request body subset.
type UpdateItemInput struct {
	TableName                 string                     `json:"TableName"`
	Key                       map[string]json.RawMessage `json:"Key"`
	UpdateExpression          string                     `json:"UpdateExpression,omitempty"`
	ConditionExpression       string                     `json:"ConditionExpression,omitempty"`
	ExpressionAttributeNames  map[string]string          `json:"ExpressionAttributeNames,omitempty"`
	ExpressionAttributeValues map[string]json.RawMessage `json:"ExpressionAttributeValues,omitempty"`
	ReturnValues              string                     `json:"ReturnValues,omitempty"`
	AttributeUpdates          map[string]any             `json:"AttributeUpdates,omitempty"`
	Expected                  map[string]any             `json:"Expected,omitempty"`
}

func parseUpdateItemInput(body []byte) (UpdateItemInput, error) {
	var input UpdateItemInput
	if err := json.Unmarshal(body, &input); err != nil {
		return UpdateItemInput{}, fmt.Errorf("invalid UpdateItem request")
	}
	return input, nil
}

func (h *Handler) executeUpdateItem(input UpdateItemInput, desc TableDescription) (map[string]any, error) {
	tableName := normalizeTableName(input.TableName)
	if tableName == "" {
		return nil, fmt.Errorf("TableName is required")
	}
	if len(input.Key) == 0 {
		return nil, fmt.Errorf("Key is required")
	}
	if strings.TrimSpace(input.UpdateExpression) == "" {
		return nil, fmt.Errorf("UpdateExpression is required")
	}
	if len(input.AttributeUpdates) > 0 {
		return nil, fmt.Errorf("AttributeUpdates is not supported")
	}
	if len(input.Expected) > 0 {
		return nil, fmt.Errorf("Expected is not supported")
	}

	getInput := GetItemInput{TableName: input.TableName, Key: input.Key}
	itemKey, err := validateGetItemKey(getInput, desc)
	if err != nil {
		return nil, err
	}

	keyNames, err := keyAttributeNames(desc.KeySchema)
	if err != nil {
		return nil, err
	}
	keySet := keyAttrSet(keyNames)

	existing, found, err := h.loadItemAttrs(tableName, itemKey)
	if err != nil {
		return nil, err
	}

	ctx := newExpressionContext(input.ExpressionAttributeNames, input.ExpressionAttributeValues)
	condition, err := parseConditionExpression(input.ConditionExpression, ctx)
	if err != nil {
		return nil, err
	}
	ok, err := condition(existing)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errConditionalCheckFailed
	}

	before := cloneAttrMap(existing)
	working := cloneAttrMap(existing)
	for name, val := range input.Key {
		working[name] = append(json.RawMessage(nil), val...)
	}

	if err := applyUpdateExpression(input.UpdateExpression, ctx, keySet, working); err != nil {
		return nil, err
	}

	if err := validateAttributeMap(working, keySet); err != nil {
		return nil, err
	}
	if err := validateKeyTypes(working, keyNames, desc.AttributeDefinitions); err != nil {
		return nil, err
	}

	itemJSON, err := json.Marshal(working)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize item")
	}
	if err := h.Store.PutItem(context.Background(), tableName, itemKey, itemJSON); err != nil {
		return nil, fmt.Errorf("failed to store item")
	}
	eventName := "MODIFY"
	if !found {
		eventName = "INSERT"
	}
	if err := h.emitStreamRecord(desc, eventName, before, found, working); err != nil {
		return nil, fmt.Errorf("failed to append stream record")
	}

	return buildMutationOutput(input.ReturnValues, before, working, found), nil
}

func buildMutationOutput(returnValues string, before, after map[string]json.RawMessage, hadItem bool) map[string]any {
	switch strings.TrimSpace(returnValues) {
	case "ALL_NEW":
		return map[string]any{"Attributes": rawMessageMapToAny(after)}
	case "ALL_OLD":
		if !hadItem {
			return map[string]any{}
		}
		return map[string]any{"Attributes": rawMessageMapToAny(before)}
	default:
		return map[string]any{}
	}
}

func (h *Handler) loadItemAttrs(tableName, itemKey string) (map[string]json.RawMessage, bool, error) {
	raw, err := h.Store.GetItem(context.Background(), tableName, itemKey)
	if err != nil {
		if errors.Is(err, state.ErrItemNotFound) {
			return map[string]json.RawMessage{}, false, nil
		}
		return nil, false, err
	}
	var attrs map[string]json.RawMessage
	if err := json.Unmarshal(raw, &attrs); err != nil {
		return nil, false, fmt.Errorf("corrupt item data")
	}
	return attrs, true, nil
}

func cloneAttrMap(src map[string]json.RawMessage) map[string]json.RawMessage {
	if len(src) == 0 {
		return map[string]json.RawMessage{}
	}
	out := make(map[string]json.RawMessage, len(src))
	for name, val := range src {
		out[name] = append(json.RawMessage(nil), val...)
	}
	return out
}

var errConditionalCheckFailed = errors.New("conditional check failed")

func conditionalCheckFailedFault() awserrors.Fault {
	return awserrors.ServiceFault(
		"ConditionalCheckFailedException",
		"The conditional request failed",
		http.StatusBadRequest,
		nil,
	)
}

func checkWriteCondition(
	expr string,
	names map[string]string,
	values map[string]json.RawMessage,
	attrs map[string]json.RawMessage,
) error {
	ctx := newExpressionContext(names, values)
	condition, err := parseConditionExpression(expr, ctx)
	if err != nil {
		return err
	}
	ok, err := condition(attrs)
	if err != nil {
		return err
	}
	if !ok {
		return errConditionalCheckFailed
	}
	return nil
}
