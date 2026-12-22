package ssm

import (
	"context"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

type parameterStringFilter struct {
	Key    string   `json:"Key"`
	Option string   `json:"Option"`
	Values []string `json:"Values"`
}

// MatchDescribeFilters returns whether metadata matches DescribeParameters ParameterFilters.
// Empty filters match all parameters. Supports Name and Type keys (Tier A subset).
func MatchDescribeFilters(meta map[string]any, filters []parameterStringFilter) bool {
	if len(filters) == 0 {
		return true
	}
	name, _ := meta["Name"].(string)
	paramType, _ := meta["Type"].(string)
	for _, f := range filters {
		if !matchDescribeParameterFilter(name, paramType, f) {
			return false
		}
	}
	return true
}

func matchDescribeParameterFilter(name, paramType string, f parameterStringFilter) bool {
	key := strings.TrimSpace(f.Key)
	switch key {
	case "Name":
		return matchDescribeNameFilter(name, f)
	case "Type":
		return matchDescribeTypeFilter(paramType, f)
	default:
		return false
	}
}

func matchDescribeTypeFilter(paramType string, f parameterStringFilter) bool {
	opt := strings.TrimSpace(f.Option)
	if opt != "Equals" {
		return false
	}
	for _, v := range f.Values {
		if paramType == strings.TrimSpace(v) {
			return true
		}
	}
	return false
}

func matchDescribeNameFilter(name string, f parameterStringFilter) bool {
	key := strings.TrimSpace(f.Key)
	if key != "Name" {
		return true
	}
	opt := strings.TrimSpace(f.Option)
	switch opt {
	case "Equals":
		for _, v := range f.Values {
			if name == strings.TrimSpace(v) {
				return true
			}
		}
		return false
	case "BeginsWith":
		for _, v := range f.Values {
			prefix := strings.TrimSpace(v)
			if prefix != "" && strings.HasPrefix(name, prefix) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

// StoredParameterToMetadata maps a store row to DescribeParameters metadata (no value).
func StoredParameterToMetadata(p *state.StoredParameter, region, accountID string) map[string]any {
	meta := map[string]any{
		"Name":             p.Name,
		"Type":             p.Type,
		"Version":          int64(p.Version),
		"LastModifiedDate": lastModifiedToEpoch(p.LastModified),
		"ARN":              BuildParameterARN(region, accountID, p.Name),
		"Tier":             ParameterTier(p),
	}
	if dt := ParameterDataType(p); dt != "" {
		meta["DataType"] = dt
	}
	return meta
}

func (h *Handler) loadParameterMetadata(ctx context.Context, name string) (map[string]any, bool) {
	p, err := h.Store.GetParameter(ctx, name)
	if err != nil {
		return nil, false
	}
	return StoredParameterToMetadata(p, h.Region, h.AccountID), true
}
