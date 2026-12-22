package cloudfront

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

// IsViewerRequest reports whether r is a CloudFront viewer (edge) request rather
// than a control-plane REST call. Viewer requests are matched by Host against a
// distribution domain name or alias.
func IsViewerRequest(r *http.Request, store state.CloudFrontStore) bool {
	if r == nil || IsCloudFrontRESTRequest(r) {
		return false
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
	default:
		return false
	}
	if store == nil {
		return false
	}
	_, ok := findDistributionByHost(r.Context(), store, r.Host)
	return ok
}

func (h *Handler) serveViewer(w http.ResponseWriter, r *http.Request) {
	dist, ok := findDistributionByHost(r.Context(), h.Store, r.Host)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var cfg distributionConfig
	if err := json.Unmarshal([]byte(dist.ConfigJSON), &cfg); err != nil {
		http.Error(w, "invalid distribution config", http.StatusInternalServerError)
		return
	}
	if strings.EqualFold(strings.TrimSpace(cfg.Enabled), "false") {
		http.NotFound(w, r)
		return
	}
	origin := originForBehavior(cfg, cfg.DefaultCacheBehavior.TargetOriginId)
	if origin == nil {
		http.NotFound(w, r)
		return
	}
	bucket, ok := s3BucketFromOriginDomain(origin.DomainName)
	if !ok || h.S3 == nil {
		http.NotFound(w, r)
		return
	}

	key := strings.TrimPrefix(r.URL.Path, "/")
	if key == "" {
		key = strings.TrimSpace(cfg.DefaultRootObject)
	}
	if key == "" {
		http.NotFound(w, r)
		return
	}

	h.serveOriginObject(w, r, bucket, key, cfg.CustomErrorResponses)
}

func (h *Handler) serveOriginObject(w http.ResponseWriter, r *http.Request, bucket, key string, customErrors customErrorResponsesXML) {
	obj, body, err := h.S3.GetObject(r.Context(), bucket, key)
	if err != nil {
		if errors.Is(err, state.ErrS3ObjectNotFound) {
			if fallbackKey, _, ok := customErrorResponseFor(customErrors, 404); ok {
				h.serveOriginObject(w, r, bucket, strings.TrimPrefix(fallbackKey, "/"), customErrorResponsesXML{})
				return
			}
			if fallbackKey, _, ok := customErrorResponseFor(customErrors, 403); ok {
				h.serveOriginObject(w, r, bucket, strings.TrimPrefix(fallbackKey, "/"), customErrorResponsesXML{})
				return
			}
		}
		http.NotFound(w, r)
		return
	}

	if obj.ContentType != "" {
		w.Header().Set("Content-Type", obj.ContentType)
	}
	if obj.ETag != "" {
		w.Header().Set("ETag", `"`+obj.ETag+`"`)
	}
	w.Header().Set("Content-Length", strconv.FormatInt(obj.Size, 10))
	w.Header().Set("X-Simulith-CloudFront", "viewer")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func customErrorResponseFor(responses customErrorResponsesXML, code int) (pagePath string, status int, ok bool) {
	for _, item := range responses.Items {
		if item.ErrorCode != code {
			continue
		}
		page := strings.TrimSpace(item.ResponsePagePath)
		if page == "" {
			continue
		}
		status = http.StatusOK
		if rc := strings.TrimSpace(item.ResponseCode); rc != "" {
			if parsed, err := strconv.Atoi(rc); err == nil {
				status = parsed
			}
		}
		return page, status, true
	}
	return "", 0, false
}

func findDistributionByHost(ctx context.Context, store state.CloudFrontStore, host string) (*state.StoredCloudFrontDistribution, bool) {
	host = hostWithoutPort(strings.ToLower(strings.TrimSpace(host)))
	if host == "" {
		return nil, false
	}
	dists, err := store.ListDistributions(ctx)
	if err != nil {
		return nil, false
	}
	for i := range dists {
		dist := &dists[i]
		if strings.EqualFold(dist.DomainName, host) {
			return dist, true
		}
		var cfg distributionConfig
		if err := json.Unmarshal([]byte(dist.ConfigJSON), &cfg); err != nil {
			continue
		}
		for _, alias := range cfg.Aliases.Items {
			if strings.EqualFold(strings.TrimSpace(alias), host) {
				return dist, true
			}
		}
	}
	return nil, false
}

func originForBehavior(cfg distributionConfig, targetOriginID string) *originXML {
	targetOriginID = strings.TrimSpace(targetOriginID)
	for i := range cfg.Origins.Items {
		if cfg.Origins.Items[i].Id == targetOriginID {
			return &cfg.Origins.Items[i]
		}
	}
	if len(cfg.Origins.Items) == 1 {
		return &cfg.Origins.Items[0]
	}
	return nil
}

func s3BucketFromOriginDomain(domain string) (string, bool) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return "", false
	}
	const suffix = ".s3."
	idx := strings.Index(domain, suffix)
	if idx <= 0 {
		return "", false
	}
	bucket := domain[:idx]
	if bucket == "" {
		return "", false
	}
	return bucket, true
}

func hostWithoutPort(host string) string {
	if idx := strings.Index(host, ":"); idx >= 0 {
		return host[:idx]
	}
	return host
}
