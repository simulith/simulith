package dynamodb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

// BatchGetItemInput is the AWS BatchGetItem request body subset.
type BatchGetItemInput struct {
	RequestItems map[string]KeysAndAttributes `json:"RequestItems"`
}

// KeysAndAttributes selects keys to read in a batch get.
type KeysAndAttributes struct {
	Keys                     []map[string]json.RawMessage `json:"Keys"`
	AttributesToGet          []string                     `json:"AttributesToGet,omitempty"`
	ConsistentRead           *bool                        `json:"ConsistentRead,omitempty"`
	ProjectionExpression     string                       `json:"ProjectionExpression,omitempty"`
	ExpressionAttributeNames map[string]string            `json:"ExpressionAttributeNames,omitempty"`
}

func parseBatchGetItemInput(body []byte) (BatchGetItemInput, error) {
	var input BatchGetItemInput
	if err := json.Unmarshal(body, &input); err != nil {
		return BatchGetItemInput{}, fmt.Errorf("invalid BatchGetItem request")
	}
	return input, nil
}

func validateBatchGetItemInput(input BatchGetItemInput) error {
	if len(input.RequestItems) == 0 {
		return fmt.Errorf("RequestItems is required")
	}
	if len(input.RequestItems) > 100 {
		return fmt.Errorf("too many tables in RequestItems")
	}
	total := 0
	for tableKey, spec := range input.RequestItems {
		if strings.TrimSpace(tableKey) == "" {
			return fmt.Errorf("table name is required")
		}
		if len(spec.Keys) == 0 {
			return fmt.Errorf("Keys is required")
		}
		if len(spec.Keys) > 100 {
			return fmt.Errorf("too many keys for table %s", tableKey)
		}
		if len(spec.AttributesToGet) > 0 {
			return fmt.Errorf("AttributesToGet is not supported")
		}
		if strings.TrimSpace(spec.ProjectionExpression) != "" {
			if _, err := parseOptionalProjectionExpression(spec.ProjectionExpression, spec.ExpressionAttributeNames); err != nil {
				return err
			}
		}
		total += len(spec.Keys)
	}
	if total > 100 {
		return fmt.Errorf("too many items requested for the BatchGetItem call")
	}
	return nil
}

func (h *Handler) batchGetItem(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseBatchGetItemInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	if err := validateBatchGetItemInput(input); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	ctx := context.Background()
	responses := make(map[string][]map[string]any, len(input.RequestItems))

	for tableKey, spec := range input.RequestItems {
		tableName, err := resolveRequestTableKey(tableKey)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
			return
		}

		desc, err := h.loadTableDescription(tableName)
		if err != nil {
			if err == state.ErrTableNotFound {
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

		items := make([]map[string]any, 0, len(spec.Keys))
		projectNames, err := parseOptionalProjectionExpression(spec.ProjectionExpression, spec.ExpressionAttributeNames)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
			return
		}
		for _, key := range spec.Keys {
			getInput := GetItemInput{TableName: tableName, Key: key}
			itemKey, err := validateGetItemKey(getInput, desc)
			if err != nil {
				writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
				return
			}

			itemJSON, err := h.Store.GetItem(ctx, tableName, itemKey)
			if err != nil {
				if err == state.ErrItemNotFound {
					continue
				}
				writeServiceError(w, op.Protocol, awserrors.Validation("failed to load item"))
				return
			}

			item, err := itemMapFromStoredJSON(itemJSON, projectNames)
			if err != nil {
				writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
				return
			}
			items = append(items, item)
		}
		if len(items) > 0 {
			responses[tableKey] = items
		}
	}

	writeJSON(w, op.Protocol, map[string]any{
		"Responses":       responses,
		"UnprocessedKeys": map[string]any{},
	})
}
