package s3_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	awssns "github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/runtime"
	verifys3 "github.com/simulith/simulith/runtime/internal/verify/s3"
	verifysns "github.com/simulith/simulith/runtime/internal/verify/sns"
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
	rep, err := verifys3.Run(context.Background(), verifys3.Options{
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
	if rep.Passed != len(verifys3.AllScenarios()) {
		t.Fatalf("expected %d passed, got %d", len(verifys3.AllScenarios()), rep.Passed)
	}
}

func TestRun_dualClient_comparePath(t *testing.T) {
	awsSrv := testSimulithServer(t)
	simSrv := testSimulithServer(t)

	newClient := func(ctx context.Context, region, endpoint string) (*awss3.Client, error) {
		return verifys3.NewSimulithClient(ctx, region, endpoint)
	}

	rep, err := verifys3.Run(context.Background(), verifys3.Options{
		SimulithEndpoint:     simSrv.URL,
		SkipAWS:              false,
		SkipAWSCleanup:       true,
		DisableStrictCleanup: true,
		Output:               io.Discard,
		NewAWSClient: func(ctx context.Context, region string) (*awss3.Client, error) {
			return newClient(ctx, region, awsSrv.URL)
		},
		NewSimulithClient: newClient,
		NewSNSClient: func(ctx context.Context, region string) (*awssns.Client, error) {
			return verifysns.NewSimulithClient(ctx, region, awsSrv.URL)
		},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.FailedAny() {
		t.Fatalf("expected dual-target parity, got %d failed: %+v", rep.Failed, rep.Results)
	}
}

func TestRun_filterSubset(t *testing.T) {
	srv := testSimulithServer(t)

	rep, err := verifys3.Run(context.Background(), verifys3.Options{
		SimulithEndpoint: srv.URL,
		SkipAWS:          true,
		Filter:           "put-get",
		Output:           io.Discard,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(rep.Results) != 1 || rep.Results[0].Name != "put-get-object" {
		t.Fatalf("unexpected results: %+v", rep.Results)
	}
}
