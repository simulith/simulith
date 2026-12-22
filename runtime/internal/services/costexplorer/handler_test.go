package costexplorer

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

type memCost struct {
	rows []state.CostUsageRow
}

func (m *memCost) AddCostUsage(ctx context.Context, day, awsService, usageType, unit string, quantity float64) error {
	m.rows = append(m.rows, state.CostUsageRow{Day: day, AWSService: awsService, UsageType: usageType, Quantity: quantity, Unit: unit})
	return nil
}

func (m *memCost) ListCostUsage(ctx context.Context, startDay, endDayExclusive string) ([]state.CostUsageRow, error) {
	var out []state.CostUsageRow
	for _, r := range m.rows {
		if r.Day >= startDay && r.Day < endDayExclusive {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memCost) ListCostUsageMonths(ctx context.Context) ([]string, error) { return nil, nil }
func (m *memCost) ClearCostUsage(ctx context.Context) error {
	m.rows = nil
	return nil
}
func (m *memCost) ReplaceFixedCostUsageForDay(ctx context.Context, day string, rows []state.CostUsageRow) error {
	var kept []state.CostUsageRow
	for _, r := range m.rows {
		if r.Day == day && strings.HasPrefix(r.UsageType, state.FixedUsagePrefix) {
			continue
		}
		kept = append(kept, r)
	}
	m.rows = append(kept, rows...)
	return nil
}

func TestGetCostAndUsage_GroupByService(t *testing.T) {
	day := time.Now().UTC().Format("2006-01-02")
	store := &memCost{
		rows: []state.CostUsageRow{
			{Day: day, AWSService: "Amazon DynamoDB", UsageType: "ReadRequestUnits", Quantity: 100, Unit: "Requests"},
			{Day: day, AWSService: "AWS Lambda", UsageType: "Request", Quantity: 50, Unit: "Requests"},
		},
	}
	h := NewHandler(store, "us-east-1")
	body := []byte(`{
		"TimePeriod": {"Start": "` + day + `", "End": "` + day + `"},
		"Granularity": "DAILY",
		"Metrics": ["UnblendedCost","UsageQuantity"],
		"GroupBy": [{"Type": "DIMENSION", "Key": "SERVICE"}]
	}`)
	op := contracts.Operation{Name: "GetCostAndUsage", Protocol: contracts.JSONProtocol11}
	// fix End: API expects end exclusive — use next day
	end := time.Now().UTC().AddDate(0, 0, 1).Format("2006-01-02")
	var req map[string]any
	_ = json.Unmarshal(body, &req)
	tp := req["TimePeriod"].(map[string]any)
	tp["End"] = end
	body, _ = json.Marshal(req)

	w := httptest.NewRecorder()
	if !h.ServeOperation(w, op, body) {
		t.Fatal("expected serve")
	}
	if w.Code != http.StatusOK {
		t.Fatalf("status %d body %s", w.Code, w.Body.String())
	}
	var out getCostAndUsageOutput
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.ResultsByTime) != 1 {
		t.Fatalf("expected 1 time slice, got %d", len(out.ResultsByTime))
	}
	if len(out.ResultsByTime[0].Groups) != 2 {
		t.Fatalf("expected 2 service groups, got %d", len(out.ResultsByTime[0].Groups))
	}
}

func TestGetCostAndUsage_GroupByUsageType(t *testing.T) {
	day := time.Now().UTC().Format("2006-01-02")
	end := time.Now().UTC().AddDate(0, 0, 1).Format("2006-01-02")
	store := &memCost{
		rows: []state.CostUsageRow{
			{Day: day, AWSService: "AWS Lambda", UsageType: "Request", Quantity: 2, Unit: "Requests"},
			{Day: day, AWSService: "AWS Lambda", UsageType: "Lambda-GB-Second", Quantity: 0.5, Unit: "GB-Second"},
		},
	}
	h := NewHandler(store, "us-east-1")
	body, _ := json.Marshal(map[string]any{
		"TimePeriod":  map[string]string{"Start": day, "End": end},
		"Granularity": "DAILY",
		"Metrics":     []string{"UnblendedCost"},
		"GroupBy":     []map[string]string{{"Type": "DIMENSION", "Key": "USAGE_TYPE"}},
	})
	op := contracts.Operation{Name: "GetCostAndUsage", Protocol: contracts.JSONProtocol11}
	w := httptest.NewRecorder()
	if !h.ServeOperation(w, op, body) {
		t.Fatal("expected serve")
	}
	var out getCostAndUsageOutput
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.ResultsByTime[0].Groups) != 2 {
		t.Fatalf("expected 2 usage type groups, got %d", len(out.ResultsByTime[0].Groups))
	}
}

func TestGetCostAndUsage_InvalidGranularity(t *testing.T) {
	h := NewHandler(&memCost{}, "us-east-1")
	body := bytes.NewBufferString(`{"TimePeriod":{"Start":"2026-11-01","End":"2026-11-02"},"Granularity":"HOURLY"}`)
	op := contracts.Operation{Name: "GetCostAndUsage", Protocol: contracts.JSONProtocol11}
	w := httptest.NewRecorder()
	h.ServeOperation(w, op, body.Bytes())
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}
