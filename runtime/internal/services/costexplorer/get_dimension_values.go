package costexplorer

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
)

type getDimensionValuesInput struct {
	TimePeriod   *timePeriod `json:"TimePeriod"`
	Dimension    string      `json:"Dimension"`
	Context      string      `json:"Context"`
	SearchString string      `json:"SearchString"`
}

type dimensionValue struct {
	Value string `json:"Value"`
}

type getDimensionValuesOutput struct {
	DimensionValues     []dimensionValue `json:"DimensionValues"`
	ReturnSize          int              `json:"ReturnSize"`
	TotalSize           int              `json:"TotalSize"`
	DimensionValueAttributes []any       `json:"DimensionValueAttributes"`
}

func (h *Handler) getDimensionValues(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var in getDimensionValuesInput
	if err := json.Unmarshal(body, &in); err != nil {
		writeValidation(w, op, "Malformed request body")
		return
	}
	dim := strings.ToUpper(strings.TrimSpace(in.Dimension))
	if dim != "SERVICE" && dim != "USAGE_TYPE" {
		writeValidation(w, op, "Dimension must be SERVICE or USAGE_TYPE")
		return
	}

	startDay := "1970-01-01"
	endDay := "9999-12-31"
	if in.TimePeriod != nil {
		if s, err := parseDay(in.TimePeriod.Start); err == nil {
			startDay = s.Format("2006-01-02")
		}
		if e, err := parseDay(in.TimePeriod.End); err == nil {
			endDay = e.Format("2006-01-02")
		}
	}

	rows, err := h.Store.ListCostUsage(context.Background(), startDay, endDay)
	if err != nil {
		writeValidation(w, op, "Failed to load usage: "+err.Error())
		return
	}

	seen := make(map[string]struct{})
	for _, r := range rows {
		val := r.AWSService
		if dim == "USAGE_TYPE" {
			val = r.UsageType
		}
		seen[val] = struct{}{}
	}

	vals := make([]string, 0, len(seen))
	for v := range seen {
		if in.SearchString != "" && !strings.Contains(strings.ToLower(v), strings.ToLower(in.SearchString)) {
			continue
		}
		vals = append(vals, v)
	}
	sort.Strings(vals)

	outVals := make([]dimensionValue, len(vals))
	for i, v := range vals {
		outVals[i] = dimensionValue{Value: v}
	}

	writeJSON(w, op, getDimensionValuesOutput{
		DimensionValues:          outVals,
		ReturnSize:               len(outVals),
		TotalSize:                len(outVals),
		DimensionValueAttributes: []any{},
	})
}
