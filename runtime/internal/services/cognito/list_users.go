package cognito

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

const defaultListUsersLimit = 60

func (h *Handler) listUsers(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		UserPoolId       string `json:"UserPoolId"`
		Limit            int    `json:"Limit"`
		PaginationToken  string `json:"PaginationToken"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	userPoolID := strings.TrimSpace(req.UserPoolId)
	if userPoolID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("UserPoolId is required"))
		return
	}
	if _, err := h.Store.GetUserPool(context.Background(), userPoolID); err != nil {
		if errors.Is(err, state.ErrCognitoPoolNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound("User pool "+userPoolID+" does not exist."))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load user pool"))
		return
	}
	limit := req.Limit
	if limit <= 0 {
		limit = defaultListUsersLimit
	}
	offset, err := decodeListUsersToken(req.PaginationToken)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("Invalid PaginationToken"))
		return
	}
	users, err := h.Store.ListUsers(context.Background(), userPoolID, limit+1, offset)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list users"))
		return
	}
	var nextToken string
	if len(users) > limit {
		users = users[:limit]
		nextToken = encodeListUsersToken(offset + limit)
	}
	out := make([]map[string]any, 0, len(users))
	for _, u := range users {
		out = append(out, userView(u))
	}
	resp := map[string]any{"Users": out}
	if nextToken != "" {
		resp["PaginationToken"] = nextToken
	}
	writeJSON(w, op.Protocol, resp)
}

func encodeListUsersToken(offset int) string {
	return base64.StdEncoding.EncodeToString([]byte(strconv.Itoa(offset)))
}

func decodeListUsersToken(token string) (int, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return 0, nil
	}
	raw, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(string(raw))
}
