package cloudfront

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) createOriginAccessControl(ctx context.Context, cfg oacConfig) (*state.StoredCloudFrontOAC, error) {
	if cfg.Name == "" {
		return nil, errInvalid("Name is required")
	}
	if cfg.OriginAccessControlOriginType == "" {
		cfg.OriginAccessControlOriginType = "s3"
	}
	if cfg.SigningBehavior == "" {
		cfg.SigningBehavior = "always"
	}
	if cfg.SigningProtocol == "" {
		cfg.SigningProtocol = "sigv4"
	}
	now := time.Now().UTC().Format(time.RFC3339)
	oac := state.StoredCloudFrontOAC{
		ID:              newResourceID(),
		Name:            cfg.Name,
		Description:     cfg.Description,
		OriginType:      cfg.OriginAccessControlOriginType,
		SigningBehavior: cfg.SigningBehavior,
		SigningProtocol: cfg.SigningProtocol,
		CreatedAt:       now,
	}
	if err := h.Store.CreateOAC(ctx, oac); err != nil {
		return nil, err
	}
	return &oac, nil
}

func (h *Handler) getOriginAccessControl(ctx context.Context, id string) (*state.StoredCloudFrontOAC, error) {
	if id == "" {
		return nil, errInvalid("OriginAccessControl id is required")
	}
	oac, err := h.Store.GetOAC(ctx, id)
	if err != nil {
		if errors.Is(err, state.ErrCloudFrontOACNotFound) {
			return nil, errNotFound("OriginAccessControl", id)
		}
		return nil, err
	}
	return oac, nil
}

func (h *Handler) createDistribution(ctx context.Context, cfg distributionConfig, tags []cloudFrontTag) (*state.StoredCloudFrontDistribution, error) {
	if cfg.DefaultCacheBehavior.TargetOriginId == "" {
		return nil, errInvalid("DefaultCacheBehavior.TargetOriginId is required")
	}
	if len(cfg.Origins.Items) == 0 {
		return nil, errInvalid("Origins must contain at least one origin")
	}
	if cfg.CallerReference == "" {
		cfg.CallerReference = newResourceID()
	}
	if cfg.Enabled == "" {
		cfg.Enabled = "true"
	}
	if cfg.Restrictions.GeoRestriction.RestrictionType == "none" {
		cfg.Restrictions.GeoRestriction.Quantity = 0
	}
	normalizeDefaultCacheBehavior(&cfg.DefaultCacheBehavior)

	for _, origin := range cfg.Origins.Items {
		if origin.OriginAccessControlId != "" {
			if _, err := h.Store.GetOAC(ctx, origin.OriginAccessControlId); err != nil {
				if errors.Is(err, state.ErrCloudFrontOACNotFound) {
					return nil, errInvalid("OriginAccessControlId " + origin.OriginAccessControlId + " not found")
				}
				return nil, err
			}
		}
	}

	configJSON, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	id := newResourceID()
	dist := state.StoredCloudFrontDistribution{
		ID:               id,
		ARN:              distributionARN(h.AccountID, id),
		DomainName:       newDistributionDomainName(),
		Status:           "Deployed",
		CallerReference:  cfg.CallerReference,
		ConfigJSON:       string(configJSON),
		ETag:             "E" + id,
		CreatedAt:        now,
		LastModifiedTime: now,
		TagsJSON:         tagsJSON(tags),
	}
	if err := h.Store.CreateDistribution(ctx, dist); err != nil {
		return nil, err
	}
	return &dist, nil
}

func (h *Handler) getDistribution(ctx context.Context, id string) (*state.StoredCloudFrontDistribution, error) {
	if id == "" {
		return nil, errInvalid("Distribution id is required")
	}
	dist, err := h.Store.GetDistribution(ctx, id)
	if err != nil {
		if errors.Is(err, state.ErrCloudFrontDistributionNotFound) {
			return nil, errNotFound("Distribution", id)
		}
		return nil, err
	}
	return dist, nil
}

func (h *Handler) listDistributions(ctx context.Context) ([]state.StoredCloudFrontDistribution, error) {
	return h.Store.ListDistributions(ctx)
}

func (h *Handler) updateDistribution(ctx context.Context, id string, cfg distributionConfig, ifMatch string) (*state.StoredCloudFrontDistribution, error) {
	if id == "" {
		return nil, errInvalid("Distribution id is required")
	}
	dist, err := h.getDistribution(ctx, id)
	if err != nil {
		return nil, err
	}
	if ifMatch != "" && ifMatch != dist.ETag {
		return nil, errPreconditionFailed("ETag mismatch")
	}

	for _, origin := range cfg.Origins.Items {
		if origin.OriginAccessControlId != "" {
			if _, err := h.Store.GetOAC(ctx, origin.OriginAccessControlId); err != nil {
				if errors.Is(err, state.ErrCloudFrontOACNotFound) {
					return nil, errInvalid("OriginAccessControlId " + origin.OriginAccessControlId + " not found")
				}
				return nil, err
			}
		}
	}
	normalizeDefaultCacheBehavior(&cfg.DefaultCacheBehavior)

	configJSON, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	dist.ConfigJSON = string(configJSON)
	dist.CallerReference = cfg.CallerReference
	dist.Status = "Deployed"
	dist.LastModifiedTime = now
	dist.ETag = newETag(dist.ID)
	if err := h.Store.UpdateDistribution(ctx, *dist); err != nil {
		return nil, err
	}
	return dist, nil
}

func (h *Handler) deleteDistribution(ctx context.Context, id, ifMatch string) error {
	if id == "" {
		return errInvalid("Distribution id is required")
	}
	dist, err := h.getDistribution(ctx, id)
	if err != nil {
		return err
	}
	if ifMatch != "" && ifMatch != dist.ETag {
		return errPreconditionFailed("ETag mismatch")
	}
	if err := h.Store.DeleteDistribution(ctx, id); err != nil {
		if errors.Is(err, state.ErrCloudFrontDistributionNotFound) {
			return errNotFound("Distribution", id)
		}
		return err
	}
	return nil
}

func (h *Handler) deleteOriginAccessControl(ctx context.Context, id string) error {
	if id == "" {
		return errInvalid("OriginAccessControl id is required")
	}
	if _, err := h.getOriginAccessControl(ctx, id); err != nil {
		return err
	}
	if err := h.Store.DeleteOAC(ctx, id); err != nil {
		if errors.Is(err, state.ErrCloudFrontOACNotFound) {
			return errNotFound("OriginAccessControl", id)
		}
		return err
	}
	return nil
}

type apiError struct {
	code    string
	message string
	status  int
}

func (e *apiError) Error() string { return e.message }

func errInvalid(message string) error {
	return &apiError{code: "InvalidArgument", message: message, status: http.StatusBadRequest}
}

func errNotFound(resource, id string) error {
	return &apiError{code: "NoSuch" + resource, message: resource + " " + id + " not found", status: http.StatusNotFound}
}

func errPreconditionFailed(message string) error {
	return &apiError{code: "PreconditionFailed", message: message, status: http.StatusPreconditionFailed}
}

func asAPIError(err error) *apiError {
	var apiErr *apiError
	if errors.As(err, &apiErr) {
		return apiErr
	}
	return &apiError{code: "InternalError", message: err.Error(), status: http.StatusInternalServerError}
}
