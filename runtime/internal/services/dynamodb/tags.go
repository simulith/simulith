package dynamodb

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

func parseTagResourceInput(body []byte) (TagResourceInput, error) {
	var input TagResourceInput
	if err := json.Unmarshal(body, &input); err != nil {
		return TagResourceInput{}, errors.New("invalid TagResource request")
	}
	return input, nil
}

func parseUntagResourceInput(body []byte) (UntagResourceInput, error) {
	var input UntagResourceInput
	if err := json.Unmarshal(body, &input); err != nil {
		return UntagResourceInput{}, errors.New("invalid UntagResource request")
	}
	return input, nil
}

func parseListTagsOfResourceInput(body []byte) (ListTagsOfResourceInput, error) {
	var input ListTagsOfResourceInput
	if err := json.Unmarshal(body, &input); err != nil {
		return ListTagsOfResourceInput{}, errors.New("invalid ListTagsOfResource request")
	}
	return input, nil
}

func validateTagResourceInput(input TagResourceInput) error {
	if strings.TrimSpace(input.ResourceArn) == "" {
		return errors.New("ResourceArn is required")
	}
	if len(input.Tags) == 0 {
		return errors.New("Tags is required")
	}
	for _, t := range input.Tags {
		if strings.TrimSpace(t.Key) == "" {
			return errors.New("Tag Key is required")
		}
	}
	return nil
}

func validateUntagResourceInput(input UntagResourceInput) error {
	if strings.TrimSpace(input.ResourceArn) == "" {
		return errors.New("ResourceArn is required")
	}
	if len(input.TagKeys) == 0 {
		return errors.New("TagKeys is required")
	}
	return nil
}

func (h *Handler) tagResource(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseTagResourceInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	if err := validateTagResourceInput(input); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	tableName, err := parseTableARN(input.ResourceArn)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	ctx := context.Background()
	stored, err := h.loadStoredTableBlob(tableName)
	if err != nil {
		if errors.Is(err, state.ErrTableNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Requested resource not found: "+input.ResourceArn,
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load table metadata"))
		return
	}

	stored.Tags = mergeTags(stored.Tags, input.Tags)
	if err := h.saveStoredTableBlob(ctx, tableName, stored); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store table metadata"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) untagResource(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseUntagResourceInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	if err := validateUntagResourceInput(input); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	tableName, err := parseTableARN(input.ResourceArn)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	ctx := context.Background()
	stored, err := h.loadStoredTableBlob(tableName)
	if err != nil {
		if errors.Is(err, state.ErrTableNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Requested resource not found: "+input.ResourceArn,
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load table metadata"))
		return
	}

	stored.Tags = removeTagKeys(stored.Tags, input.TagKeys)
	if err := h.saveStoredTableBlob(ctx, tableName, stored); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store table metadata"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) listTagsOfResource(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseListTagsOfResourceInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	if strings.TrimSpace(input.ResourceArn) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("ResourceArn is required"))
		return
	}

	tableName, err := parseTableARN(input.ResourceArn)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	stored, err := h.loadStoredTableBlob(tableName)
	if err != nil {
		if errors.Is(err, state.ErrTableNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Requested resource not found: "+input.ResourceArn,
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load table metadata"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"Tags": tagsForResponse(stored.Tags),
	})
}

func (h *Handler) loadStoredTableBlob(tableName string) (storedTable, error) {
	raw, err := h.Store.GetTable(context.Background(), tableName)
	if err != nil {
		return storedTable{}, err
	}
	return unmarshalStoredTableBlob(raw)
}

func (h *Handler) saveStoredTableBlob(ctx context.Context, tableName string, stored storedTable) error {
	raw, err := marshalStoredTableBlob(stored)
	if err != nil {
		return err
	}
	return h.Store.UpdateTable(ctx, tableName, raw)
}
