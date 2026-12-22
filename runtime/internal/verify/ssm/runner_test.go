package ssm_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	awsssm "github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/runtime"
	verifyssm "github.com/simulith/simulith/runtime/internal/verify/ssm"
)

func testSimulithServer(t *testing.T) *httptest.Server {
	t.Helper()

	dir := t.TempDir()
	dbPath := dir + "/state.db"
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Host: "127.0.0.1",
		Port: "4566",
		Auth: config.Auth{Region: "us-east-1"},
		State: config.State{
			Driver: "sqlite",
			Path:   dbPath,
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
	report, err := verifyssm.Run(context.Background(), verifyssm.Options{
		SimulithEndpoint: srv.URL,
		SkipAWS:          true,
		Output:           &buf,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.FailedAny() {
		t.Fatalf("expected all pass, got %d failed:\n%s", report.Failed, buf.String())
	}
	if report.Passed != 11 {
		t.Fatalf("expected 10 passed, got %d", report.Passed)
	}
}

func TestRun_dualClient_comparePath(t *testing.T) {
	awsSrv := testSimulithServer(t)
	simSrv := testSimulithServer(t)

	newClient := func(ctx context.Context, region, endpoint string) (*awsssm.Client, error) {
		return verifyssm.NewSimulithClient(ctx, region, endpoint)
	}

	report, err := verifyssm.Run(context.Background(), verifyssm.Options{
		SimulithEndpoint:     simSrv.URL,
		SkipAWS:              false,
		SkipAWSCleanup:       true,
		DisableStrictCleanup: true,
		Output:               io.Discard,
		NewAWSClient: func(ctx context.Context, region string) (*awsssm.Client, error) {
			return newClient(ctx, region, awsSrv.URL)
		},
		NewSimulithClient: newClient,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.FailedAny() {
		t.Fatalf("expected dual-target parity, got %d failed: %+v", report.Failed, report.Results)
	}
	if report.Passed != 11 {
		t.Fatalf("expected 10 passed, got %d", report.Passed)
	}
}

func TestRun_filterSubset(t *testing.T) {
	srv := testSimulithServer(t)

	report, err := verifyssm.Run(context.Background(), verifyssm.Options{
		SimulithEndpoint: srv.URL,
		SkipAWS:          true,
		Filter:           "put-get",
		Output:           io.Discard,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(report.Results) != 1 || report.Results[0].Name != "put-get-parameter" {
		t.Fatalf("unexpected results: %+v", report.Results)
	}
}
