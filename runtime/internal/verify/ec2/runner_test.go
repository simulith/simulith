package ec2_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/runtime"
	verifyec2 "github.com/simulith/simulith/runtime/internal/verify/ec2"
)

func testSimulithServer(t *testing.T) *httptest.Server {
	t.Helper()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Host: "127.0.0.1",
		Port: "4566",
		Auth: config.Auth{Region: "us-east-1"},
		State: config.State{
			Driver: "sqlite",
			Path:   dir + "/state.db",
		},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)
	return httptest.NewServer(mux)
}

func TestRun_skipAWS_allScenariosPass(t *testing.T) {
	srv := testSimulithServer(t)

	var buf bytes.Buffer
	report, err := verifyec2.Run(context.Background(), verifyec2.Options{
		Region:           "us-east-1",
		SimulithEndpoint: srv.URL,
		SkipAWS:          true,
		Output:           &buf,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.HasFailures() {
		t.Fatalf("failures: passed=%d failed=%d\n%s", report.Passed, report.Failed, buf.String())
	}
	if report.Passed != len(verifyec2.AllScenarios()) {
		t.Fatalf("expected %d passed, got %d", len(verifyec2.AllScenarios()), report.Passed)
	}
}
