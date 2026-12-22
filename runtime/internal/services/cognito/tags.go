package cognito

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

type tagResourceRequest struct {
	ResourceArn string            `json:"ResourceArn"`
	Tags        map[string]string `json:"Tags"`
}

type untagResourceRequest struct {
	ResourceArn string   `json:"ResourceArn"`
	TagKeys     []string `json:"TagKeys"`
}

type listTagsRequest struct {
	ResourceArn string `json:"ResourceArn"`
}

func poolIDFromResourceARN(arn string) (string, bool) {
	arn = strings.TrimSpace(arn)
	const prefix = ":userpool/"
	idx := strings.LastIndex(arn, prefix)
	if idx < 0 {
		return "", false
	}
	id := strings.TrimSpace(arn[idx+len(prefix):])
	if id == "" || strings.Contains(id, "/") {
		return "", false
	}
	return id, true
}

func parseTagsMapJSON(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" {
		return map[string]string{}
	}
	var tags map[string]string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		return map[string]string{}
	}
	if tags == nil {
		return map[string]string{}
	}
	return tags
}

func tagsMapJSON(tags map[string]string) string {
	if len(tags) == 0 {
		return "{}"
	}
	b, err := json.Marshal(tags)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func mergeTagMaps(existing, incoming map[string]string) map[string]string {
	out := make(map[string]string, len(existing)+len(incoming))
	for k, v := range existing {
		if k != "" {
			out[k] = v
		}
	}
	for k, v := range incoming {
		if k != "" {
			out[k] = v
		}
	}
	return out
}

func removeTagKeys(tags map[string]string, keys []string) map[string]string {
	out := make(map[string]string, len(tags))
	for k, v := range tags {
		out[k] = v
	}
	for _, key := range keys {
		delete(out, key)
	}
	return out
}

func tagsFromAnyMap(in map[string]any) map[string]string {
	if len(in) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		if k == "" {
			continue
		}
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

func (h *Handler) loadPoolForTags(ctx context.Context, arn string) (*state.StoredCognitoUserPool, awserrors.Fault, bool) {
	poolID, ok := poolIDFromResourceARN(arn)
	if !ok || strings.TrimSpace(arn) == "" {
		return nil, awserrors.Validation("ResourceArn is required"), false
	}
	pool, err := h.Store.GetUserPool(ctx, poolID)
	if err != nil {
		if err == state.ErrCognitoPoolNotFound {
			return nil, resourceNotFound("User pool not found"), false
		}
		return nil, awserrors.Validation("failed to load user pool"), false
	}
	return pool, awserrors.Fault{}, true
}

func (h *Handler) tagResource(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req tagResourceRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	if len(req.Tags) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("Tags is required"))
		return
	}
	pool, fault, ok := h.loadPoolForTags(context.Background(), req.ResourceArn)
	if !ok {
		writeServiceError(w, op.Protocol, fault)
		return
	}
	merged := mergeTagMaps(parseTagsMapJSON(pool.TagsJSON), req.Tags)
	pool.TagsJSON = tagsMapJSON(merged)
	if err := h.Store.UpdateUserPoolTags(context.Background(), pool.ID, pool.TagsJSON); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store user pool tags"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) untagResource(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req untagResourceRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	if len(req.TagKeys) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("TagKeys is required"))
		return
	}
	pool, fault, ok := h.loadPoolForTags(context.Background(), req.ResourceArn)
	if !ok {
		writeServiceError(w, op.Protocol, fault)
		return
	}
	updated := removeTagKeys(parseTagsMapJSON(pool.TagsJSON), req.TagKeys)
	pool.TagsJSON = tagsMapJSON(updated)
	if err := h.Store.UpdateUserPoolTags(context.Background(), pool.ID, pool.TagsJSON); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store user pool tags"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) listTagsForResource(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req listTagsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	pool, fault, ok := h.loadPoolForTags(context.Background(), req.ResourceArn)
	if !ok {
		writeServiceError(w, op.Protocol, fault)
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"Tags": parseTagsMapJSON(pool.TagsJSON),
	})
}
