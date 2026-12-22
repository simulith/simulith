package dynamodb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

// TransactWriteItemsInput is the AWS TransactWriteItems request body subset.
type TransactWriteItemsInput struct {
	TransactItems []TransactWriteItem `json:"TransactItems"`
}

// TransactWriteItem is one action in a transaction.
type TransactWriteItem struct {
	ConditionCheck *ConditionCheck `json:"ConditionCheck,omitempty"`
	Put            *Put            `json:"Put,omitempty"`
	Delete         *Delete         `json:"Delete,omitempty"`
	Update         *Update         `json:"Update,omitempty"`
}

// Put is a transact put action.
type Put struct {
	TableName                 string                     `json:"TableName"`
	Item                      map[string]json.RawMessage `json:"Item"`
	ConditionExpression       string                     `json:"ConditionExpression,omitempty"`
	ExpressionAttributeNames  map[string]string          `json:"ExpressionAttributeNames,omitempty"`
	ExpressionAttributeValues map[string]json.RawMessage  `json:"ExpressionAttributeValues,omitempty"`
}

// Delete is a transact delete action.
type Delete struct {
	TableName                 string                     `json:"TableName"`
	Key                       map[string]json.RawMessage `json:"Key"`
	ConditionExpression       string                     `json:"ConditionExpression,omitempty"`
	ExpressionAttributeNames  map[string]string          `json:"ExpressionAttributeNames,omitempty"`
	ExpressionAttributeValues map[string]json.RawMessage `json:"ExpressionAttributeValues,omitempty"`
}

// Update is a transact update action.
type Update struct {
	TableName                 string                     `json:"TableName"`
	Key                       map[string]json.RawMessage `json:"Key"`
	UpdateExpression          string                     `json:"UpdateExpression"`
	ConditionExpression       string                     `json:"ConditionExpression,omitempty"`
	ExpressionAttributeNames  map[string]string          `json:"ExpressionAttributeNames,omitempty"`
	ExpressionAttributeValues map[string]json.RawMessage  `json:"ExpressionAttributeValues,omitempty"`
}

// ConditionCheck is a transact condition-only action.
type ConditionCheck struct {
	TableName                 string                     `json:"TableName"`
	Key                       map[string]json.RawMessage `json:"Key"`
	ConditionExpression       string                     `json:"ConditionExpression"`
	ExpressionAttributeNames  map[string]string          `json:"ExpressionAttributeNames,omitempty"`
	ExpressionAttributeValues map[string]json.RawMessage `json:"ExpressionAttributeValues,omitempty"`
}

func parseTransactWriteItemsInput(body []byte) (TransactWriteItemsInput, error) {
	var input TransactWriteItemsInput
	if err := json.Unmarshal(body, &input); err != nil {
		return TransactWriteItemsInput{}, fmt.Errorf("invalid TransactWriteItems request")
	}
	return input, nil
}

func validateTransactWriteItemsInput(input TransactWriteItemsInput) error {
	if len(input.TransactItems) == 0 {
		return fmt.Errorf("TransactItems is required")
	}
	if len(input.TransactItems) > 100 {
		return fmt.Errorf("too many items in TransactItems")
	}
	for _, item := range input.TransactItems {
		if err := validateTransactWriteItem(item); err != nil {
			return err
		}
	}
	return nil
}

func validateTransactWriteItem(item TransactWriteItem) error {
	count := 0
	if item.ConditionCheck != nil {
		count++
	}
	if item.Put != nil {
		count++
	}
	if item.Delete != nil {
		count++
	}
	if item.Update != nil {
		count++
	}
	if count != 1 {
		return fmt.Errorf("TransactItems must contain exactly one of ConditionCheck, Put, Delete, or Update")
	}
	return nil
}

func (h *Handler) transactWriteItems(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseTransactWriteItemsInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	if err := validateTransactWriteItemsInput(input); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	ctx := context.Background()
	seen := make(map[string]struct{}, len(input.TransactItems))
	pending := make([]pendingWrite, 0, len(input.TransactItems))
	reasons := make([]cancellationReason, 0, len(input.TransactItems))
	cancelled := false

	for _, item := range input.TransactItems {
		reason, plan, dup, prepErr := h.prepareTransactWriteItem(item, seen)
		if prepErr != nil {
			if errors.Is(prepErr, state.ErrTableNotFound) {
				writeServiceError(w, op.Protocol, awserrors.ServiceFault(
					"ResourceNotFoundException",
					"Cannot do operations on a non-existent table",
					http.StatusBadRequest,
					nil,
				))
				return
			}
			writeServiceError(w, op.Protocol, awserrors.Validation(prepErr.Error()))
			return
		}
		if dup {
			writeServiceError(w, op.Protocol, awserrors.Validation(
				"Transaction request cannot include multiple operations on one item",
			))
			return
		}
		reasons = append(reasons, reason)
		if reason.Code != "None" {
			cancelled = true
		} else if plan.apply != nil {
			pending = append(pending, plan)
		}
	}

	if cancelled {
		writeServiceError(w, op.Protocol, transactionCanceledFault(reasons))
		return
	}

	for _, p := range pending {
		if err := p.apply(ctx); err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to apply transaction"))
			return
		}
	}

	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) prepareTransactWriteItem(
	item TransactWriteItem,
	seen map[string]struct{},
) (cancellationReason, pendingWrite, bool, error) {
	switch {
	case item.Put != nil:
		tableName, err := resolveRequestTableKey(item.Put.TableName)
		if err != nil {
			return noneCancellationReason(), pendingWrite{}, false, err
		}
		desc, err := h.loadTableForTransact(tableName)
		if err != nil {
			return noneCancellationReason(), pendingWrite{}, false, err
		}
		itemKey, plan, err := h.planPutTransact(*item.Put, desc)
		if err != nil {
			if errors.Is(err, errConditionalCheckFailed) {
				return conditionalCheckCancellationReason(), pendingWrite{}, false, nil
			}
			return noneCancellationReason(), pendingWrite{}, false, err
		}
		if dup := markTransactTarget(seen, tableName, itemKey); dup {
			return noneCancellationReason(), pendingWrite{}, true, nil
		}
		return noneCancellationReason(), plan, false, nil

	case item.Delete != nil:
		tableName, err := resolveRequestTableKey(item.Delete.TableName)
		if err != nil {
			return noneCancellationReason(), pendingWrite{}, false, err
		}
		desc, err := h.loadTableForTransact(tableName)
		if err != nil {
			return noneCancellationReason(), pendingWrite{}, false, err
		}
		itemKey, plan, err := h.planDeleteTransact(*item.Delete, desc)
		if err != nil {
			if errors.Is(err, errConditionalCheckFailed) {
				return conditionalCheckCancellationReason(), pendingWrite{}, false, nil
			}
			return noneCancellationReason(), pendingWrite{}, false, err
		}
		if dup := markTransactTarget(seen, tableName, itemKey); dup {
			return noneCancellationReason(), pendingWrite{}, true, nil
		}
		return noneCancellationReason(), plan, false, nil

	case item.Update != nil:
		tableName, err := resolveRequestTableKey(item.Update.TableName)
		if err != nil {
			return noneCancellationReason(), pendingWrite{}, false, err
		}
		desc, err := h.loadTableForTransact(tableName)
		if err != nil {
			return noneCancellationReason(), pendingWrite{}, false, err
		}
		itemKey, plan, err := h.planUpdateTransact(*item.Update, desc)
		if err != nil {
			if errors.Is(err, errConditionalCheckFailed) {
				return conditionalCheckCancellationReason(), pendingWrite{}, false, nil
			}
			return noneCancellationReason(), pendingWrite{}, false, err
		}
		if dup := markTransactTarget(seen, tableName, itemKey); dup {
			return noneCancellationReason(), pendingWrite{}, true, nil
		}
		return noneCancellationReason(), plan, false, nil

	case item.ConditionCheck != nil:
		tableName, err := resolveRequestTableKey(item.ConditionCheck.TableName)
		if err != nil {
			return noneCancellationReason(), pendingWrite{}, false, err
		}
		desc, err := h.loadTableForTransact(tableName)
		if err != nil {
			return noneCancellationReason(), pendingWrite{}, false, err
		}
		itemKey, err := h.checkConditionCheck(*item.ConditionCheck, desc)
		if err != nil {
			if errors.Is(err, errConditionalCheckFailed) {
				return conditionalCheckCancellationReason(), pendingWrite{}, false, nil
			}
			return noneCancellationReason(), pendingWrite{}, false, err
		}
		if dup := markTransactTarget(seen, tableName, itemKey); dup {
			return noneCancellationReason(), pendingWrite{}, true, nil
		}
		return noneCancellationReason(), pendingWrite{}, false, nil

	default:
		return noneCancellationReason(), pendingWrite{}, false, fmt.Errorf("invalid transact item")
	}
}

func markTransactTarget(seen map[string]struct{}, tableName, itemKey string) bool {
	target := transactItemTarget(tableName, itemKey)
	if _, ok := seen[target]; ok {
		return true
	}
	seen[target] = struct{}{}
	return false
}
