package lambda

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) layerArn(layerName string, version int) string {
	return fmt.Sprintf("arn:aws:lambda:%s:%s:layer:%s:%d", h.Region, h.AccountID, layerName, version)
}

func parseLayerArn(arn string) (layerName string, version int, err error) {
	const marker = ":layer:"
	idx := strings.Index(arn, marker)
	if idx < 0 {
		return "", 0, fmt.Errorf("invalid layer ARN")
	}
	rest := arn[idx+len(marker):]
	parts := strings.Split(rest, ":")
	if len(parts) < 2 {
		return "", 0, fmt.Errorf("invalid layer ARN")
	}
	layerName = parts[0]
	version, err = strconv.Atoi(parts[1])
	if err != nil || version <= 0 {
		return "", 0, fmt.Errorf("invalid layer version in ARN")
	}
	return layerName, version, nil
}

// normalizeLayerName accepts a layer name or ARN prefix (serverless-latest-layer-version
// passes a full layer ARN when ACCOUNT_ID is a literal, not AWS::AccountId).
func normalizeLayerName(name string) string {
	const marker = ":layer:"
	idx := strings.Index(name, marker)
	if idx < 0 {
		return name
	}
	rest := name[idx+len(marker):]
	if j := strings.Index(rest, ":"); j >= 0 {
		return rest[:j]
	}
	return rest
}

func (h *Handler) resolveLayerArns(ctx context.Context, layerArns []string) error {
	for _, arn := range layerArns {
		name, version, err := parseLayerArn(arn)
		if err != nil {
			return &invalidParamError{msg: err.Error()}
		}
		if _, err := h.Store.GetLayerVersion(ctx, name, version); err != nil {
			if errors.Is(err, state.ErrLayerNotFound) {
				return &invalidParamError{msg: fmt.Sprintf("Layer version not found: %s", arn)}
			}
			return err
		}
	}
	return nil
}
