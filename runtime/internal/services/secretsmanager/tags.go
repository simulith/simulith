package secretsmanager

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

type tagEntry struct {
	Key   string `json:"Key"`
	Value string `json:"Value"`
}

type tagResourceRequest struct {
	SecretId string     `json:"SecretId"`
	Tags     []tagEntry `json:"Tags"`
}

type untagResourceRequest struct {
	SecretId string   `json:"SecretId"`
	TagKeys  []string `json:"TagKeys"`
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

func tagsMapFromEntries(entries []tagEntry) map[string]string {
	if len(entries) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(entries))
	for _, entry := range entries {
		key := strings.TrimSpace(entry.Key)
		if key == "" {
			continue
		}
		out[key] = entry.Value
	}
	return out
}

func tagsEntriesFromMap(tags map[string]string) []tagEntry {
	if len(tags) == 0 {
		return nil
	}
	out := make([]tagEntry, 0, len(tags))
	for k, v := range tags {
		if k == "" {
			continue
		}
		out = append(out, tagEntry{Key: k, Value: v})
	}
	return out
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

func (h *Handler) loadSecretForTags(ctx context.Context, secretID string) (*state.StoredSecret, awserrors.Fault, bool) {
	secretID = strings.TrimSpace(secretID)
	if secretID == "" {
		return nil, awserrors.Validation("SecretId is required"), false
	}
	sec, err := h.loadSecret(ctx, secretID)
	if err != nil {
		if err == state.ErrSecretNotFound {
			return nil, resourceNotFound(secretID), false
		}
		return nil, awserrors.Validation("failed to load secret"), false
	}
	return sec, awserrors.Fault{}, true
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
	sec, fault, ok := h.loadSecretForTags(context.Background(), req.SecretId)
	if !ok {
		writeServiceError(w, op.Protocol, fault)
		return
	}
	incoming := tagsMapFromEntries(req.Tags)
	merged := mergeTagMaps(parseTagsMapJSON(sec.TagsJSON), incoming)
	tagsJSON := tagsMapJSON(merged)
	if err := h.Store.UpdateSecretTags(context.Background(), sec.ARN, tagsJSON); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store secret tags"))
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
	sec, fault, ok := h.loadSecretForTags(context.Background(), req.SecretId)
	if !ok {
		writeServiceError(w, op.Protocol, fault)
		return
	}
	updated := removeTagKeys(parseTagsMapJSON(sec.TagsJSON), req.TagKeys)
	tagsJSON := tagsMapJSON(updated)
	if err := h.Store.UpdateSecretTags(context.Background(), sec.ARN, tagsJSON); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store secret tags"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func secretTagsResponse(tagsJSON string) []tagEntry {
	return tagsEntriesFromMap(parseTagsMapJSON(tagsJSON))
}
