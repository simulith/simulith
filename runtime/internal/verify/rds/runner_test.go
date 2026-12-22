package rds_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/runtime"
	verifyrds "github.com/simulith/simulith/runtime/internal/verify/rds"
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

func TestRun_skipAWS_allScenariosPassOrSkip(t *testing.T) {
	srv := testSimulithServer(t)

	var buf bytes.Buffer
	rep, err := verifyrds.Run(context.Background(), verifyrds.Options{
		SimulithEndpoint: srv.URL,
		SkipAWS:          true,
		Output:           &buf,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.FailedAny() {
		t.Fatalf("expected no failures, got %d failed:\n%s", rep.Failed, buf.String())
	}

	_, dockerErr := exec.LookPath("docker")
	if dockerErr == nil {
		if err := exec.Command("docker", "info").Run(); err != nil {
			dockerErr = err
		}
	}
	expectedPass := len(verifyrds.AllScenarios())
	if dockerErr != nil {
		expectedPass = 0
		if rep.Skipped != len(verifyrds.AllScenarios()) {
			t.Fatalf("expected all skipped without docker, got passed=%d skipped=%d:\n%s",
				rep.Passed, rep.Skipped, buf.String())
		}
		return
	}
	if rep.Passed != expectedPass {
		n := len(verifyrds.AllScenarios())
		// Embedded httptest Simulith cannot start the Postgres sidecar even when the runner has Docker.
		if rep.Passed == 0 && rep.Skipped == n && rep.Failed == 0 {
			return
		}
		t.Fatalf("expected %d passed, got %d (skipped %d):\n%s",
			expectedPass, rep.Passed, rep.Skipped, buf.String())
	}
}
