package dynamodb

import (
	"context"
	"errors"
	"net/http"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) deleteTable(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseDeleteTableInput(body)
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

	desc, err := unmarshalStoredTable(raw)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("corrupt table metadata"))
		return
	}

	if tableDeletionProtectionEnabled(desc) {
		writeServiceError(w, op.Protocol, awserrors.Validation(
			"Table deletion protection is enabled, unable to delete table",
		))
		return
	}

	if err := h.Store.DeleteTable(ctx, name); err != nil {
		if errors.Is(err, state.ErrTableNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Cannot do operations on a non-existent table",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete table"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"TableDescription": desc,
	})
}
