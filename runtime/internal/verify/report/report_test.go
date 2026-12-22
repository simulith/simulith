package report_test

import (
	"os"
	"strings"
	"testing"
	"time"

	verifydynamodb "github.com/simulith/simulith/runtime/internal/verify/dynamodb"
	verifyssm "github.com/simulith/simulith/runtime/internal/verify/ssm"
	verifysqs "github.com/simulith/simulith/runtime/internal/verify/sqs"
	"github.com/simulith/simulith/runtime/internal/verify/report"
)

func TestCompatibilityPercent(t *testing.T) {
	t.Parallel()

	parity100 := report.CompatibilityPercent(6, 6, report.ModeParity)
	if parity100 == nil || *parity100 != 100 {
		t.Fatalf("expected 100%% parity, got %v", parity100)
	}

	parity50 := report.CompatibilityPercent(3, 6, report.ModeParity)
	if parity50 == nil || *parity50 != 50 {
		t.Fatalf("expected 50%% parity, got %v", parity50)
	}

	smoke := report.CompatibilityPercent(6, 6, report.ModeSmoke)
	if smoke != nil {
		t.Fatalf("expected nil for smoke, got %v", *smoke)
	}

	empty := report.CompatibilityPercent(0, 0, report.ModeParity)
	if empty != nil {
		t.Fatalf("expected nil for zero total, got %v", *empty)
	}
}

func TestFromDynamoDB_parity(t *testing.T) {
	t.Parallel()

	ts := time.Date(2026, 5, 28, 12, 0, 0, 0, time.UTC)
	run := &verifydynamodb.Report{
		Results: []verifydynamodb.ScenarioResult{
			{Name: "put-get-item", Passed: true},
			{Name: "query", Passed: false, Error: "mismatch", Diff: "a != b"},
		},
		Passed: 1,
		Failed: 1,
	}

	got := report.FromDynamoDB(run, report.DynamoDBMeta{
		Region:           "us-east-1",
		SimulithEndpoint: "http://127.0.0.1:4566",
		SkipAWS:          false,
		Timestamp:        ts,
	})

	if got.Version != report.Version {
		t.Fatalf("version = %d, want %d", got.Version, report.Version)
	}
	if got.Service != "dynamodb" || got.Mode != report.ModeParity {
		t.Fatalf("service/mode = %s/%s", got.Service, got.Mode)
	}
	if got.Summary.Total != 2 || got.Summary.Passed != 1 || got.Summary.Failed != 1 {
		t.Fatalf("summary = %+v", got.Summary)
	}
	if got.Summary.CompatibilityPercent == nil || *got.Summary.CompatibilityPercent != 50 {
		t.Fatalf("compatibility percent = %v", got.Summary.CompatibilityPercent)
	}
	if len(got.Scenarios) != 2 || got.Scenarios[1].Diff != "a != b" {
		t.Fatalf("scenarios = %+v", got.Scenarios)
	}
}

func TestFromSSM_parity(t *testing.T) {
	t.Parallel()

	ts := time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC)
	run := &verifyssm.Report{
		Results: []verifyssm.ScenarioResult{
			{Name: "put-get-parameter", Passed: true},
			{Name: "delete-parameter", Passed: false, Error: "mismatch"},
		},
		Passed: 1,
		Failed: 1,
	}

	got := report.FromSSM(run, report.SSMMeta{
		Region:           "us-east-1",
		SimulithEndpoint: "http://127.0.0.1:4566",
		SkipAWS:          false,
		Timestamp:        ts,
	})

	if got.Service != "ssm" || got.Mode != report.ModeParity {
		t.Fatalf("service/mode = %s/%s", got.Service, got.Mode)
	}
	if got.Summary.Total != 2 || got.Summary.Passed != 1 {
		t.Fatalf("summary = %+v", got.Summary)
	}
}

func TestFromSSM_smoke(t *testing.T) {
	t.Parallel()

	run := &verifyssm.Report{Passed: 5, Failed: 0, Results: []verifyssm.ScenarioResult{
		{Name: "put-get-parameter", Passed: true},
	}}
	got := report.FromSSM(run, report.SSMMeta{SkipAWS: true})

	if got.Mode != report.ModeSmoke || got.Service != "ssm" {
		t.Fatalf("mode/service = %s/%s", got.Mode, got.Service)
	}
	if got.Summary.CompatibilityPercent != nil {
		t.Fatalf("expected nil compatibility percent in smoke mode")
	}
}

func TestFromSQS_parity(t *testing.T) {
	t.Parallel()

	run := &verifysqs.Report{
		Results: []verifysqs.ScenarioResult{
			{Name: "send-receive-delete", Passed: true},
			{Name: "get-queue-attributes", Passed: false, Error: "mismatch"},
		},
		Passed: 1,
		Failed: 1,
	}

	got := report.FromSQS(run, report.SQSMeta{
		Region:           "us-east-1",
		SimulithEndpoint: "http://127.0.0.1:4566",
		SkipAWS:          false,
	})

	if got.Service != "sqs" || got.Mode != report.ModeParity {
		t.Fatalf("service/mode = %s/%s", got.Service, got.Mode)
	}
	if got.Summary.Total != 2 || got.Summary.Passed != 1 {
		t.Fatalf("summary = %+v", got.Summary)
	}
}

func TestFromSQS_smoke(t *testing.T) {
	t.Parallel()

	run := &verifysqs.Report{Passed: 3, Failed: 0, Results: []verifysqs.ScenarioResult{
		{Name: "create-get-queue-url", Passed: true},
	}}
	got := report.FromSQS(run, report.SQSMeta{SkipAWS: true})

	if got.Mode != report.ModeSmoke || got.Service != "sqs" {
		t.Fatalf("mode/service = %s/%s", got.Mode, got.Service)
	}
}

func TestFromDynamoDB_smoke(t *testing.T) {
	t.Parallel()

	run := &verifydynamodb.Report{Passed: 6, Failed: 0, Results: []verifydynamodb.ScenarioResult{
		{Name: "scan", Passed: true},
	}}
	got := report.FromDynamoDB(run, report.DynamoDBMeta{SkipAWS: true})

	if got.Mode != report.ModeSmoke {
		t.Fatalf("mode = %s", got.Mode)
	}
	if got.Summary.CompatibilityPercent != nil {
		t.Fatalf("expected nil compatibility percent in smoke mode")
	}
}

func TestJSONRoundTrip(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := dir + "/report.json"
	pct := 100.0
	original := &report.CompatibilityReport{
		Version:   report.Version,
		Service:   "dynamodb",
		Mode:      report.ModeParity,
		Timestamp: time.Date(2026, 5, 28, 12, 0, 0, 0, time.UTC),
		Region:    "us-east-1",
		Summary: report.Summary{
			Total:                1,
			Passed:               1,
			Failed:               0,
			CompatibilityPercent: &pct,
		},
		Scenarios: []report.ScenarioRecord{{Name: "put-get-item", Passed: true}},
	}

	if err := report.WriteJSON(path, original); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	got, err := report.ReadJSON(path)
	if err != nil {
		t.Fatalf("ReadJSON: %v", err)
	}
	if got.Service != "dynamodb" || got.Summary.Passed != 1 {
		t.Fatalf("round-trip mismatch: %+v", got)
	}
	if got.Summary.CompatibilityPercent == nil || *got.Summary.CompatibilityPercent != 100 {
		t.Fatalf("percent = %v", got.Summary.CompatibilityPercent)
	}
}

func TestRenderHTML_structuredDiff(t *testing.T) {
	t.Parallel()

	html, err := report.RenderHTML(&report.CompatibilityReport{
		Service: "dynamodb",
		Mode:    report.ModeParity,
		Summary: report.Summary{Total: 1, Passed: 0, Failed: 1},
		Scenarios: []report.ScenarioRecord{{
			Name:   "put-get-item",
			Passed: false,
			Error:  "mismatch",
			DiffDetail: &report.DiffDetail{
				Path:     "Item.Name.S",
				AWS:      `"x"`,
				Simulith: `"y"`,
			},
		}},
	})
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	body := string(html)
	for _, want := range []string{"Item.Name.S", "AWS", "Simulith", "x", "y"} {
		if !strings.Contains(body, want) {
			t.Fatalf("html missing %q", want)
		}
	}
}

func TestJSONRoundTrip_diffDetail(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := dir + "/report.json"
	original := &report.CompatibilityReport{
		Version: report.Version,
		Service: "dynamodb",
		Mode:    report.ModeParity,
		Summary: report.Summary{Total: 1, Passed: 0, Failed: 1},
		Scenarios: []report.ScenarioRecord{{
			Name:   "query",
			Passed: false,
			Diff:   "first difference at: Item.Name.S",
			DiffDetail: &report.DiffDetail{
				Path:     "Item.Name.S",
				AWS:      `"a"`,
				Simulith: `"b"`,
			},
		}},
	}
	if err := report.WriteJSON(path, original); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	got, err := report.ReadJSON(path)
	if err != nil {
		t.Fatalf("ReadJSON: %v", err)
	}
	detail := got.Scenarios[0].DiffDetail
	if detail == nil || detail.Path != "Item.Name.S" {
		t.Fatalf("diffDetail = %+v", detail)
	}
}

func TestRenderHTML(t *testing.T) {
	t.Parallel()

	pct := 100.0
	html, err := report.RenderHTML(&report.CompatibilityReport{
		Version:   report.Version,
		Service:   "dynamodb",
		Mode:      report.ModeParity,
		Timestamp: time.Date(2026, 5, 28, 12, 0, 0, 0, time.UTC),
		Region:    "us-east-1",
		Summary: report.Summary{
			Total:                1,
			Passed:               1,
			Failed:               0,
			CompatibilityPercent: &pct,
		},
		Scenarios: []report.ScenarioRecord{{Name: "put-get-item", Passed: true}},
	})
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	body := string(html)
	for _, want := range []string{"Simulith Compatibility Report", "put-get-item", "PASS", "100%"} {
		if !strings.Contains(body, want) {
			t.Fatalf("html missing %q", want)
		}
	}
}

func TestRenderHTML_smokeShowsNA(t *testing.T) {
	t.Parallel()

	html, err := report.RenderHTML(&report.CompatibilityReport{
		Service: "dynamodb",
		Mode:    report.ModeSmoke,
		Summary: report.Summary{Total: 6, Passed: 6, Failed: 0},
	})
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if !strings.Contains(string(html), "N/A") {
		t.Fatal("expected N/A for smoke mode compatibility")
	}
}

func TestSummaryLine(t *testing.T) {
	t.Parallel()

	pct := 83.0
	line := report.SummaryLine(&report.CompatibilityReport{
		Service: "dynamodb",
		Mode:    report.ModeParity,
		Summary: report.Summary{Total: 6, Passed: 5, Failed: 1, CompatibilityPercent: &pct},
	})
	if !strings.Contains(line, "83%") || !strings.Contains(line, "5/6") {
		t.Fatalf("summary line = %q", line)
	}

	smoke := report.SummaryLine(&report.CompatibilityReport{
		Service: "dynamodb",
		Mode:    report.ModeSmoke,
		Summary: report.Summary{Total: 6, Passed: 6, Failed: 0},
	})
	if !strings.Contains(smoke, "N/A") {
		t.Fatalf("smoke summary = %q", smoke)
	}
}

func TestWriteHTML(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := dir + "/report.html"
	if err := report.WriteHTML(path, &report.CompatibilityReport{
		Service: "dynamodb",
		Mode:    report.ModeSmoke,
		Summary: report.Summary{Total: 1, Passed: 1},
		Scenarios: []report.ScenarioRecord{{Name: "scan", Passed: true}},
	}); err != nil {
		t.Fatalf("WriteHTML: %v", err)
	}
	if _, err := os.ReadFile(path); err != nil {
		t.Fatalf("read html: %v", err)
	}
}
