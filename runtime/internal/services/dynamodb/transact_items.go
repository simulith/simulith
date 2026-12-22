package dynamodb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

type cancellationReason struct {
	Code    string
	Message string
	Item    map[string]any
}

func cancellationReasonMap(r cancellationReason) map[string]any {
	out := map[string]any{"Code": r.Code}
	if r.Message != "" {
		out["Message"] = r.Message
	}
	if len(r.Item) > 0 {
		out["Item"] = r.Item
	}
	return out
}

func noneCancellationReason() cancellationReason {
	return cancellationReason{Code: "None"}
}

func conditionalCheckCancellationReason() cancellationReason {
	return cancellationReason{
		Code:    "ConditionalCheckFailed",
		Message: "The conditional request failed",
	}
}

func transactionCanceledFault(reasons []cancellationReason) awserrors.Fault {
	codes := make([]string, 0, len(reasons))
	reasonMaps := make([]map[string]any, 0, len(reasons))
	for _, r := range reasons {
		codes = append(codes, r.Code)
		reasonMaps = append(reasonMaps, cancellationReasonMap(r))
	}
	msg := "Transaction cancelled, please refer cancellation reasons for specific reasons [" + strings.Join(codes, ", ") + "]"
	return awserrors.ServiceFault(
		"TransactionCanceledException",
		msg,
		http.StatusBadRequest,
		map[string]any{"CancellationReasons": reasonMaps},
	)
}

func transactItemTarget(tableName, itemKey string) string {
	return tableName + "\x00" + itemKey
}

type pendingWrite struct {
	apply func(context.Context) error
}

func (h *Handler) loadTableForTransact(tableName string) (TableDescription, error) {
	desc, err := h.loadTableDescription(tableName)
	if err != nil {
		if err == state.ErrTableNotFound {
			return TableDescription{}, state.ErrTableNotFound
		}
		return TableDescription{}, fmt.Errorf("failed to load table metadata")
	}
	return desc, nil
}

func (h *Handler) planPutTransact(put Put, desc TableDescription) (string, pendingWrite, error) {
	tableName := normalizeTableName(put.TableName)
	putInput := PutItemInput{
		TableName:                 tableName,
		Item:                      put.Item,
		ConditionExpression:       put.ConditionExpression,
		ExpressionAttributeNames:  put.ExpressionAttributeNames,
		ExpressionAttributeValues: put.ExpressionAttributeValues,
	}
	itemKey, itemJSON, err := validatePutItemInput(putInput, desc)
	if err != nil {
		return "", pendingWrite{}, err
	}
	existing, found, err := h.loadItemAttrs(tableName, itemKey)
	if err != nil {
		return "", pendingWrite{}, err
	}
	if err := checkWriteCondition(
		put.ConditionExpression,
		put.ExpressionAttributeNames,
		put.ExpressionAttributeValues,
		existing,
	); err != nil {
		return itemKey, pendingWrite{}, err
	}
	return itemKey, pendingWrite{
		apply: func(ctx context.Context) error {
			if err := h.Store.PutItem(ctx, tableName, itemKey, itemJSON); err != nil {
				return err
			}
			var after map[string]json.RawMessage
			if err := json.Unmarshal(itemJSON, &after); err != nil {
				return err
			}
			eventName := "INSERT"
			if found {
				eventName = "MODIFY"
			}
			return h.emitStreamRecord(desc, eventName, existing, found, after)
		},
	}, nil
}

func (h *Handler) planDeleteTransact(del Delete, desc TableDescription) (string, pendingWrite, error) {
	tableName := normalizeTableName(del.TableName)
	delInput := DeleteItemInput{
		TableName:                 tableName,
		Key:                       del.Key,
		ConditionExpression:       del.ConditionExpression,
		ExpressionAttributeNames:  del.ExpressionAttributeNames,
		ExpressionAttributeValues: del.ExpressionAttributeValues,
	}
	itemKey, err := validateGetItemKey(GetItemInput{TableName: tableName, Key: del.Key}, desc)
	if err != nil {
		return "", pendingWrite{}, err
	}
	existing, _, err := h.loadItemAttrs(tableName, itemKey)
	if err != nil {
		return "", pendingWrite{}, err
	}
	if err := checkWriteCondition(
		del.ConditionExpression,
		del.ExpressionAttributeNames,
		del.ExpressionAttributeValues,
		existing,
	); err != nil {
		return itemKey, pendingWrite{}, err
	}
	return itemKey, pendingWrite{
		apply: func(ctx context.Context) error {
			_, err := h.executeDeleteItem(delInput, desc)
			return err
		},
	}, nil
}

func (h *Handler) planUpdateTransact(up Update, desc TableDescription) (string, pendingWrite, error) {
	tableName := normalizeTableName(up.TableName)
	upInput := UpdateItemInput{
		TableName:                 tableName,
		Key:                       up.Key,
		UpdateExpression:          up.UpdateExpression,
		ConditionExpression:       up.ConditionExpression,
		ExpressionAttributeNames:  up.ExpressionAttributeNames,
		ExpressionAttributeValues: up.ExpressionAttributeValues,
	}
	itemKey, itemJSON, before, found, err := planUpdateItemJSON(h, upInput, desc)
	if err != nil {
		return itemKey, pendingWrite{}, err
	}
	return itemKey, pendingWrite{
		apply: func(ctx context.Context) error {
			if err := h.Store.PutItem(ctx, tableName, itemKey, itemJSON); err != nil {
				return err
			}
			var after map[string]json.RawMessage
			if err := json.Unmarshal(itemJSON, &after); err != nil {
				return err
			}
			eventName := "MODIFY"
			if !found {
				eventName = "INSERT"
			}
			return h.emitStreamRecord(desc, eventName, before, found, after)
		},
	}, nil
}

func planUpdateItemJSON(h *Handler, input UpdateItemInput, desc TableDescription) (itemKey string, itemJSON []byte, before map[string]json.RawMessage, found bool, err error) {
	tableName := normalizeTableName(input.TableName)
	if tableName == "" {
		return "", nil, nil, false, fmt.Errorf("TableName is required")
	}
	if len(input.Key) == 0 {
		return "", nil, nil, false, fmt.Errorf("Key is required")
	}
	if strings.TrimSpace(input.UpdateExpression) == "" {
		return "", nil, nil, false, fmt.Errorf("UpdateExpression is required")
	}

	itemKey, err = validateGetItemKey(GetItemInput{TableName: input.TableName, Key: input.Key}, desc)
	if err != nil {
		return "", nil, nil, false, err
	}

	keyNames, err := keyAttributeNames(desc.KeySchema)
	if err != nil {
		return "", nil, nil, false, err
	}
	keySet := keyAttrSet(keyNames)

	existing, found, err := h.loadItemAttrs(tableName, itemKey)
	if err != nil {
		return "", nil, nil, false, err
	}

	ctx := newExpressionContext(input.ExpressionAttributeNames, input.ExpressionAttributeValues)
	condition, err := parseConditionExpression(input.ConditionExpression, ctx)
	if err != nil {
		return "", nil, nil, false, err
	}
	ok, err := condition(existing)
	if err != nil {
		return "", nil, nil, false, err
	}
	if !ok {
		return itemKey, nil, nil, false, errConditionalCheckFailed
	}

	before = cloneAttrMap(existing)
	working := cloneAttrMap(existing)
	for name, val := range input.Key {
		working[name] = append(json.RawMessage(nil), val...)
	}
	if err := applyUpdateExpression(input.UpdateExpression, ctx, keySet, working); err != nil {
		return "", nil, nil, false, err
	}
	if err := validateAttributeMap(working, keySet); err != nil {
		return "", nil, nil, false, err
	}
	if err := validateKeyTypes(working, keyNames, desc.AttributeDefinitions); err != nil {
		return "", nil, nil, false, err
	}
	itemJSON, err = json.Marshal(working)
	if err != nil {
		return "", nil, nil, false, fmt.Errorf("failed to serialize item")
	}
	return itemKey, itemJSON, before, found, nil
}

func (h *Handler) checkConditionCheck(cc ConditionCheck, desc TableDescription) (string, error) {
	tableName := normalizeTableName(cc.TableName)
	if strings.TrimSpace(cc.ConditionExpression) == "" {
		return "", fmt.Errorf("ConditionExpression is required")
	}
	itemKey, err := validateGetItemKey(GetItemInput{TableName: tableName, Key: cc.Key}, desc)
	if err != nil {
		return "", err
	}
	existing, _, err := h.loadItemAttrs(tableName, itemKey)
	if err != nil {
		return "", err
	}
	if err := checkWriteCondition(
		cc.ConditionExpression,
		cc.ExpressionAttributeNames,
		cc.ExpressionAttributeValues,
		existing,
	); err != nil {
		return itemKey, err
	}
	return itemKey, nil
}
