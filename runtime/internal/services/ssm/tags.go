package ssm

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

const resourceTypeParameter = "Parameter"

type addTagsToResourceRequest struct {
	ResourceType string   `json:"ResourceType"`
	ResourceID   string   `json:"ResourceId"`
	Tags         []APITag `json:"Tags"`
}

type removeTagsFromResourceRequest struct {
	ResourceType string   `json:"ResourceType"`
	ResourceID   string   `json:"ResourceId"`
	TagKeys      []string `json:"TagKeys"`
}

func (h *Handler) addTagsToResource(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req addTagsToResourceRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	if fault, ok := validateParameterTagRequest(req.ResourceType, req.ResourceID, true); !ok {
		writeServiceError(w, op.Protocol, fault)
		return
	}
	if len(req.Tags) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("Tags is required"))
		return
	}

	ctx := context.Background()
	p, fault, ok := h.loadParameterForTagging(ctx, req.ResourceID)
	if !ok {
		writeServiceError(w, op.Protocol, fault)
		return
	}

	tagsJSON, err := mergeTagsIntoJSON(p.TagsJSON, req.Tags)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid Tags"))
		return
	}
	if err := h.saveParameterTags(ctx, p, tagsJSON); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store parameter tags"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) removeTagsFromResource(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req removeTagsFromResourceRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	if fault, ok := validateParameterTagRequest(req.ResourceType, req.ResourceID, true); !ok {
		writeServiceError(w, op.Protocol, fault)
		return
	}
	if len(req.TagKeys) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("TagKeys is required"))
		return
	}

	ctx := context.Background()
	p, fault, ok := h.loadParameterForTagging(ctx, req.ResourceID)
	if !ok {
		writeServiceError(w, op.Protocol, fault)
		return
	}

	tagsJSON, err := removeTagKeysFromJSON(p.TagsJSON, req.TagKeys)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid TagKeys"))
		return
	}
	if err := h.saveParameterTags(ctx, p, tagsJSON); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store parameter tags"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{})
}

func validateParameterTagRequest(resourceType, resourceID string, strictName bool) (awserrors.Fault, bool) {
	if strings.TrimSpace(resourceType) != resourceTypeParameter {
		return awserrors.ServiceFault(
			"InvalidResourceType",
			"Resource type not supported in this API version",
			http.StatusBadRequest,
			nil,
		), false
	}
	name := strings.TrimSpace(resourceID)
	if err := ValidateParameterName(name); err != nil {
		if strictName {
			return awserrors.Validation(err.Error()), false
		}
		return awserrors.Validation("InvalidResourceId"), false
	}
	return awserrors.Fault{}, true
}

func (h *Handler) loadParameterForTagging(ctx context.Context, resourceID string) (*state.StoredParameter, awserrors.Fault, bool) {
	name := strings.TrimSpace(resourceID)
	p, err := h.Store.GetParameter(ctx, name)
	if err != nil {
		if errors.Is(err, state.ErrParameterNotFound) {
			return nil, awserrors.ServiceFault(
				"InvalidResourceId",
				"The resource ID is not valid. Verify the ID and try again.",
				http.StatusBadRequest,
				nil,
			), false
		}
		return nil, awserrors.Validation("failed to load parameter"), false
	}
	return p, awserrors.Fault{}, true
}

func (h *Handler) saveParameterTags(ctx context.Context, p *state.StoredParameter, tagsJSON []byte) error {
	p.TagsJSON = tagsJSON
	return h.Store.PutParameter(ctx, *p)
}
