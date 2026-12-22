package dynamodb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

// TransactGetItemsInput is the AWS TransactGetItems request body subset.
type TransactGetItemsInput struct {
	TransactItems []TransactGetItem `json:"TransactItems"`
}

// TransactGetItem is one get in a transaction.
type TransactGetItem struct {
	Get Get `json:"Get"`
}

// Get is a transact get action.
type Get struct {
	TableName                string                     `json:"TableName"`
	Key                      map[string]json.RawMessage `json:"Key"`
	ProjectionExpression     string                     `json:"ProjectionExpression,omitempty"`
	ExpressionAttributeNames map[string]string          `json:"ExpressionAttributeNames,omitempty"`
}

func parseTransactGetItemsInput(body []byte) (TransactGetItemsInput, error) {
	var input TransactGetItemsInput
	if err := json.Unmarshal(body, &input); err != nil {
		return TransactGetItemsInput{}, fmt.Errorf("invalid TransactGetItems request")
	}
	return input, nil
}

func validateTransactGetItemsInput(input TransactGetItemsInput) error {
	if len(input.TransactItems) == 0 {
		return fmt.Errorf("TransactItems is required")
	}
	if len(input.TransactItems) > 100 {
		return fmt.Errorf("too many items in TransactItems")
	}
	for _, item := range input.TransactItems {
		if strings.TrimSpace(item.Get.TableName) == "" {
			return fmt.Errorf("TableName is required")
		}
		if len(item.Get.Key) == 0 {
			return fmt.Errorf("Key is required")
		}
		if strings.TrimSpace(item.Get.ProjectionExpression) != "" {
			if _, err := parseOptionalProjectionExpression(item.Get.ProjectionExpression, item.Get.ExpressionAttributeNames); err != nil {
				return err
			}
		}
	}
	return nil
}

func (h *Handler) transactGetItems(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseTransactGetItemsInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	if err := validateTransactGetItemsInput(input); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	ctx := context.Background()
	responses := make([]any, 0, len(input.TransactItems))

	for _, item := range input.TransactItems {
		tableName, err := resolveRequestTableKey(item.Get.TableName)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
			return
		}
		desc, err := h.loadTableForTransact(tableName)
		if err != nil {
			if errors.Is(err, state.ErrTableNotFound) {
				writeServiceError(w, op.Protocol, awserrors.ServiceFault(
					"ResourceNotFoundException",
					"Cannot do operations on a non-existent table",
					http.StatusBadRequest,
					nil,
				))
				return
			}
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to load table metadata"))
			return
		}

		getInput := GetItemInput{TableName: tableName, Key: item.Get.Key}
		itemKey, err := validateGetItemKey(getInput, desc)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
			return
		}

		itemJSON, err := h.Store.GetItem(ctx, tableName, itemKey)
		if err != nil {
			if errors.Is(err, state.ErrItemNotFound) {
				responses = append(responses, nil)
				continue
			}
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to load item"))
			return
		}

		projectNames, err := parseOptionalProjectionExpression(item.Get.ProjectionExpression, item.Get.ExpressionAttributeNames)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
			return
		}
		attrs, err := itemMapFromStoredJSON(itemJSON, projectNames)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
			return
		}
		responses = append(responses, map[string]any{"Item": attrs})
	}

	writeJSON(w, op.Protocol, map[string]any{
		"Responses": responses,
	})
}
