package dynamodb

import (
	"context"
	"fmt"
	"net/http"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) listTables(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseListTablesInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	limit, err := resolveListTablesLimit(input.Limit)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	page, err := h.Store.ListTables(context.Background(), state.ListTablesFilter{
		ExclusiveStartTableName: normalizeTableName(input.ExclusiveStartTableName),
		Limit:                   limit,
	})
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list tables"))
		return
	}

	out := map[string]any{
		"TableNames": page.TableNames,
	}
	if page.LastEvaluatedTableName != "" {
		out["LastEvaluatedTableName"] = page.LastEvaluatedTableName
	}
	writeJSON(w, op.Protocol, out)
}

func resolveListTablesLimit(raw *int) (int, error) {
	if raw == nil {
		return state.ListTablesDefaultLimit, nil
	}
	if *raw < 1 || *raw > state.ListTablesMaxLimit {
		return 0, fmt.Errorf("Limit must be between 1 and %d", state.ListTablesMaxLimit)
	}
	return *raw, nil
}
