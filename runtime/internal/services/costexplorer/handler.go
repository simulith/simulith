package costexplorer

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

// Handler serves Cost Explorer JSON operations (subset).
type Handler struct {
	Store  state.CostUsageStore
	Region string
}

// NewHandler builds a Cost Explorer handler.
func NewHandler(store state.CostUsageStore, region string) *Handler {
	if region == "" {
		region = "us-east-1"
	}
	return &Handler{Store: store, Region: region}
}

// ServeOperation dispatches Cost Explorer operations.
func (h *Handler) ServeOperation(w http.ResponseWriter, op contracts.Operation, body []byte) bool {
	switch op.Name {
	case "GetCostAndUsage":
		h.getCostAndUsage(w, op, body)
		return true
	case "GetDimensionValues":
		h.getDimensionValues(w, op, body)
		return true
	default:
		return false
	}
}

func writeJSON(w http.ResponseWriter, op contracts.Operation, v any) {
	w.Header().Set("Content-Type", op.Protocol.MediaType())
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(v)
}

func writeValidation(w http.ResponseWriter, op contracts.Operation, msg string) {
	awserrors.Write(w, op.Protocol, "com.amazonaws.ce", awserrors.Validation(msg))
}

type timePeriod struct {
	Start string `json:"Start"`
	End   string `json:"End"`
}

type groupDefinition struct {
	Type string `json:"Type"`
	Key  string `json:"Key"`
}

type getCostAndUsageInput struct {
	TimePeriod *timePeriod       `json:"TimePeriod"`
	Granularity string           `json:"Granularity"`
	Metrics     []string         `json:"Metrics"`
	GroupBy     []groupDefinition `json:"GroupBy"`
	Filter      json.RawMessage  `json:"Filter"`
}

type metricValue struct {
	Amount string `json:"Amount"`
	Unit   string `json:"Unit"`
}

type group struct {
	Keys    []string               `json:"Keys"`
	Metrics map[string]metricValue `json:"Metrics"`
}

type resultByTime struct {
	TimePeriod timePeriod             `json:"TimePeriod"`
	Total      map[string]metricValue `json:"Total,omitempty"`
	Groups     []group                `json:"Groups,omitempty"`
	Estimated  bool                   `json:"Estimated"`
}

type getCostAndUsageOutput struct {
	ResultsByTime []resultByTime `json:"ResultsByTime"`
	DimensionValueAttributes []any `json:"DimensionValueAttributes"`
}

func metricAmount(v float64) string {
	if v == 0 {
		return "0"
	}
	return strings.TrimRight(strings.TrimRight(formatFloat(v), "0"), ".")
}

func formatFloat(v float64) string {
	b, _ := json.Marshal(v)
	s := strings.Trim(string(b), `"`)
	return s
}
