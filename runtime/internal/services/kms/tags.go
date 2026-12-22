package kms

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

type tagEntry struct {
	TagKey   string `json:"TagKey"`
	TagValue string `json:"TagValue"`
}

type tagResourceRequest struct {
	KeyId string     `json:"KeyId"`
	Tags  []tagEntry `json:"Tags"`
}

type untagResourceRequest struct {
	KeyId   string   `json:"KeyId"`
	TagKeys []string `json:"TagKeys"`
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
		key := strings.TrimSpace(entry.TagKey)
		if key == "" {
			continue
		}
		out[key] = entry.TagValue
	}
	return out
}

func tagsEntriesFromMap(tags map[string]string) []map[string]string {
	if len(tags) == 0 {
		return nil
	}
	out := make([]map[string]string, 0, len(tags))
	for k, v := range tags {
		if k == "" {
			continue
		}
		out = append(out, map[string]string{
			"TagKey":   k,
			"TagValue": v,
		})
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

func (h *Handler) loadKeyForTags(ctx context.Context, keyID string) (*state.StoredKMSKey, awserrors.Fault, bool) {
	keyID = strings.TrimSpace(keyID)
	if keyID == "" {
		return nil, awserrors.Validation("KeyId is required"), false
	}
	key, err := h.Store.GetKey(ctx, keyID)
	if err != nil {
		if errors.Is(err, state.ErrKMSKeyNotFound) || errors.Is(err, state.ErrKMSAliasNotFound) {
			return nil, notFoundException("Key '" + keyID + "' does not exist"), false
		}
		return nil, awserrors.Validation("failed to load key"), false
	}
	return key, awserrors.Fault{}, true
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
	key, fault, ok := h.loadKeyForTags(context.Background(), req.KeyId)
	if !ok {
		writeServiceError(w, op.Protocol, fault)
		return
	}
	incoming := tagsMapFromEntries(req.Tags)
	merged := mergeTagMaps(parseTagsMapJSON(key.TagsJSON), incoming)
	tagsJSON := tagsMapJSON(merged)
	if err := h.Store.UpdateKeyTags(context.Background(), key.KeyID, tagsJSON); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store key tags"))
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
	key, fault, ok := h.loadKeyForTags(context.Background(), req.KeyId)
	if !ok {
		writeServiceError(w, op.Protocol, fault)
		return
	}
	updated := removeTagKeys(parseTagsMapJSON(key.TagsJSON), req.TagKeys)
	tagsJSON := tagsMapJSON(updated)
	if err := h.Store.UpdateKeyTags(context.Background(), key.KeyID, tagsJSON); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store key tags"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}
