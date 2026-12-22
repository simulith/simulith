package vpc_test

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
	verifyvpc "github.com/simulith/simulith/runtime/internal/verify/vpc"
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
	rep, err := verifyvpc.Run(context.Background(), verifyvpc.Options{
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

	_, nodeErr := exec.LookPath("node")
	expectedPass := len(verifyvpc.AllScenarios())
	if nodeErr != nil {
		if rep.Skipped != 1 || rep.Passed != expectedPass-1 {
			t.Fatalf("expected %d passed 1 skipped without node, got passed=%d skipped=%d:\n%s",
				expectedPass-1, rep.Passed, rep.Skipped, buf.String())
		}
		return
	}
	if rep.Passed != expectedPass {
		t.Fatalf("expected %d passed, got %d (skipped %d):\n%s",
			expectedPass, rep.Passed, rep.Skipped, buf.String())
	}
}
