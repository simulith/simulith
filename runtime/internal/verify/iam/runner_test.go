package iam_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/runtime"
	verifyiam "github.com/simulith/simulith/runtime/internal/verify/iam"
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
	rep, err := verifyiam.Run(context.Background(), verifyiam.Options{
		SimulithEndpoint: srv.URL,
		SkipAWS:          true,
		Output:           &buf,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.FailedAny() {
		t.Fatalf("expected all pass, got %d failed:\n%s", rep.Failed, buf.String())
	}
	if rep.Passed != len(verifyiam.AllScenarios()) {
		t.Fatalf("expected %d passed, got %d:\n%s", len(verifyiam.AllScenarios()), rep.Passed, buf.String())
	}
}

func TestAllScenarios_count(t *testing.T) {
	if got := len(verifyiam.AllScenarios()); got != 7 {
		t.Fatalf("expected 7 scenarios, got %d", got)
	}
}
