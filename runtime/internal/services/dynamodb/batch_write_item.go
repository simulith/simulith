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

// BatchWriteItemInput is the AWS BatchWriteItem request body subset.
type BatchWriteItemInput struct {
	RequestItems map[string][]WriteRequest `json:"RequestItems"`
}

// WriteRequest is one put or delete in a batch.
type WriteRequest struct {
	PutRequest    *PutRequest    `json:"PutRequest,omitempty"`
	DeleteRequest *DeleteRequest `json:"DeleteRequest,omitempty"`
}

// PutRequest is a batch put entry.
type PutRequest struct {
	Item map[string]json.RawMessage `json:"Item"`
}

// DeleteRequest is a batch delete entry.
type DeleteRequest struct {
	Key map[string]json.RawMessage `json:"Key"`
}

func parseBatchWriteItemInput(body []byte) (BatchWriteItemInput, error) {
	var input BatchWriteItemInput
	if err := json.Unmarshal(body, &input); err != nil {
		return BatchWriteItemInput{}, fmt.Errorf("invalid BatchWriteItem request")
	}
	return input, nil
}

func resolveRequestTableKey(key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", fmt.Errorf("table name is required")
	}
	if strings.HasPrefix(key, "arn:aws:dynamodb:") {
		return parseTableARN(key)
	}
	return normalizeTableName(key), nil
}

func validateBatchWriteItemInput(input BatchWriteItemInput) error {
	if len(input.RequestItems) == 0 {
		return fmt.Errorf("RequestItems is required")
	}
	if len(input.RequestItems) > 25 {
		return fmt.Errorf("too many tables in RequestItems")
	}
	total := 0
	for tableKey, reqs := range input.RequestItems {
		if strings.TrimSpace(tableKey) == "" {
			return fmt.Errorf("table name is required")
		}
		if len(reqs) == 0 {
			return fmt.Errorf("WriteRequests is required")
		}
		if len(reqs) > 25 {
			return fmt.Errorf("too many write requests for table %s", tableKey)
		}
		total += len(reqs)
		for _, req := range reqs {
			if err := validateWriteRequest(req); err != nil {
				return err
			}
		}
	}
	if total > 25 {
		return fmt.Errorf("too many write requests")
	}
	return nil
}

func validateWriteRequest(req WriteRequest) error {
	hasPut := req.PutRequest != nil
	hasDel := req.DeleteRequest != nil
	if hasPut == hasDel {
		return fmt.Errorf("PutRequest or DeleteRequest is required")
	}
	if hasPut {
		if len(req.PutRequest.Item) == 0 {
			return fmt.Errorf("Item is required")
		}
	}
	if hasDel {
		if len(req.DeleteRequest.Key) == 0 {
			return fmt.Errorf("Key is required")
		}
	}
	return nil
}

func (h *Handler) batchWriteItem(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseBatchWriteItemInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	if err := validateBatchWriteItemInput(input); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	ctx := context.Background()
	for tableKey, reqs := range input.RequestItems {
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

		for _, req := range reqs {
			if req.PutRequest != nil {
				putInput := PutItemInput{
					TableName: tableName,
					Item:      req.PutRequest.Item,
				}
				itemKey, itemJSON, err := validatePutItemInput(putInput, desc)
				if err != nil {
					writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
					return
				}
				existing, found, err := h.loadItemAttrs(tableName, itemKey)
				if err != nil {
					writeServiceError(w, op.Protocol, awserrors.Validation("failed to load item"))
					return
				}
				if err := h.Store.PutItem(ctx, tableName, itemKey, itemJSON); err != nil {
					writeServiceError(w, op.Protocol, awserrors.Validation("failed to store item"))
					return
				}
				var after map[string]json.RawMessage
				if err := json.Unmarshal(itemJSON, &after); err != nil {
					writeServiceError(w, op.Protocol, awserrors.Validation("failed to append stream record"))
					return
				}
				eventName := "INSERT"
				if found {
					eventName = "MODIFY"
				}
				if err := h.emitStreamRecord(desc, eventName, existing, found, after); err != nil {
					writeServiceError(w, op.Protocol, awserrors.Validation("failed to append stream record"))
					return
				}
				continue
			}

			delInput := DeleteItemInput{
				TableName: tableName,
				Key:       req.DeleteRequest.Key,
			}
			if _, err := h.executeDeleteItem(delInput, desc); err != nil {
				writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
				return
			}
		}
	}

	writeJSON(w, op.Protocol, map[string]any{
		"UnprocessedItems": map[string]any{},
	})
}
