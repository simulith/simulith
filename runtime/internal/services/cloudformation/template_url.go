package cloudformation

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

func resolveTemplateBody(ctx context.Context, s3 state.S3Store, templateBody, templateURL string) (string, error) {
	if templateBody != "" {
		return templateBody, nil
	}
	if templateURL == "" {
		return "", fmt.Errorf("TemplateBody or TemplateURL is required")
	}
	if s3 == nil {
		return "", fmt.Errorf("TemplateURL requires S3")
	}
	bucket, key, err := parseTemplateURL(templateURL)
	if err != nil {
		return "", err
	}
	_, body, err := s3.GetObject(ctx, bucket, key)
	if err != nil {
		return "", fmt.Errorf("fetch template from S3: %w", err)
	}
	return string(body), nil
}

func parseTemplateURL(raw string) (bucket, key string, err error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", "", fmt.Errorf("invalid TemplateURL: %w", err)
	}
	host := strings.ToLower(u.Host)
	path := strings.TrimPrefix(u.Path, "/")
	if path == "" {
		return "", "", fmt.Errorf("invalid TemplateURL path")
	}
	switch {
	case host == "s3.amazonaws.com" || strings.HasPrefix(host, "s3.") && strings.Contains(host, "amazonaws.com"):
		parts := strings.SplitN(path, "/", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return "", "", fmt.Errorf("invalid path-style TemplateURL")
		}
		return parts[0], parts[1], nil
	case strings.Contains(host, ".s3.") || strings.HasSuffix(host, ".s3.amazonaws.com"):
		bucket = strings.Split(host, ".")[0]
		if bucket == "" {
			return "", "", fmt.Errorf("invalid virtual-hosted TemplateURL")
		}
		return bucket, path, nil
	default:
		// Simulith / LocalStack path-style on custom host: /bucket/key
		parts := strings.SplitN(path, "/", 2)
		if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
			return parts[0], parts[1], nil
		}
		return "", "", fmt.Errorf("unsupported TemplateURL host %q", u.Host)
	}
}
