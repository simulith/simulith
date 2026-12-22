package dynamodb

import (
	"context"
	"errors"
	"net/http"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) updateTable(w http.ResponseWriter, op contracts.Operation, body []byte) {
	if err := validateUpdateTableUnsupportedFields(body); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	input, err := parseUpdateTableInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	name := normalizeTableName(input.TableName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("TableName is required"))
		return
	}

	ctx := context.Background()
	raw, err := h.Store.GetTable(ctx, name)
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

	stored, err := unmarshalStoredTableBlob(raw)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("corrupt table metadata"))
		return
	}

	prevARN := stored.Description.LatestStreamArn
	wasEnabled := streamEnabled(stored.Description.StreamSpecification)
	updated, err := applyUpdateTable(stored.Description, input)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	nowEnabled := streamEnabled(updated.StreamSpecification)
	if wasEnabled && !nowEnabled {
		updated.LatestStreamArn = ""
	}
	var opened *state.StoredDynamoDBStream
	if !wasEnabled && nowEnabled {
		row, err := h.assignStream(&updated)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
			return
		}
		if err := h.Store.PutDynamoDBStream(ctx, row); err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to store stream"))
			return
		}
		opened = &row
	}

	stored.Description = updated
	outRaw, err := marshalStoredTableBlob(stored)
	if err != nil {
		if opened != nil {
			_ = h.Store.DeleteDynamoDBStream(ctx, opened.StreamArn)
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to serialize table metadata"))
		return
	}

	if err := h.Store.UpdateTable(ctx, name, outRaw); err != nil {
		if opened != nil {
			_ = h.Store.DeleteDynamoDBStream(ctx, opened.StreamArn)
		}
		if errors.Is(err, state.ErrTableNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Cannot do operations on a non-existent table",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store table metadata"))
		return
	}
	if wasEnabled && !nowEnabled && prevARN != "" {
		if err := h.closeStream(ctx, prevARN); err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to close stream"))
			return
		}
	}

	writeJSON(w, op.Protocol, map[string]any{
		"TableDescription": updated,
	})
}
