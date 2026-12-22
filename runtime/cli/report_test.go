package cli_test

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/cli"
	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/runtime"
	"github.com/simulith/simulith/runtime/internal/verify/report"
)

func TestVerifyDynamoDB_writesJSONReport(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()
	cli.ResetReportFlags()

	dir := t.TempDir()
	reportPath := filepath.Join(dir, "report.json")

	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "dynamodb", "--skip-aws", "--endpoint", srv.URL, "--output", reportPath})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify dynamodb: %v", err)
	}

	got, err := report.ReadJSON(reportPath)
	if err != nil {
		t.Fatalf("ReadJSON: %v", err)
	}
	if got.Mode != report.ModeSmoke {
		t.Fatalf("mode = %s", got.Mode)
	}
	if got.Summary.Total != 7 || got.Summary.Passed != 7 {
		t.Fatalf("summary = %+v", got.Summary)
	}
	if got.Summary.CompatibilityPercent != nil {
		t.Fatal("smoke report must omit compatibility percent")
	}
}

func TestReport_fromJSON(t *testing.T) {
	cli.ResetReportFlags()

	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "report.json")
	pct := 100.0
	if err := report.WriteJSON(jsonPath, &report.CompatibilityReport{
		Version:   report.Version,
		Service:   "dynamodb",
		Mode:      report.ModeParity,
		Timestamp: time.Now().UTC(),
		Region:    "us-east-1",
		Summary: report.Summary{
			Total:                2,
			Passed:               2,
			Failed:               0,
			CompatibilityPercent: &pct,
		},
		Scenarios: []report.ScenarioRecord{
			{Name: "put-get-item", Passed: true},
			{Name: "query", Passed: true},
		},
	}); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}

	htmlPath := filepath.Join(dir, "report.html")
	var out bytes.Buffer
	cmd := cli.RootCommand()
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"report", "--input", jsonPath, "--output-html", htmlPath})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("report: %v", err)
	}

	if _, err := os.Stat(htmlPath); err != nil {
		t.Fatalf("html file: %v", err)
	}
	if !strings.Contains(out.String(), "100%") || !strings.Contains(out.String(), "2/2") {
		t.Fatalf("stdout = %q", out.String())
	}
}

func TestReport_defaultInputMissingFails(t *testing.T) {
	cli.ResetReportFlags()

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"report"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected failure when default report missing")
	}
}
