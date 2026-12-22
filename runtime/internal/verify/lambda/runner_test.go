package lambda_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	awslambda "github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/runtime"
	verifylambda "github.com/simulith/simulith/runtime/internal/verify/lambda"
	verifysqs "github.com/simulith/simulith/runtime/internal/verify/sqs"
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
	rep, err := verifylambda.Run(context.Background(), verifylambda.Options{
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
	expected := len(verifylambda.AllScenarios())
	if nodeSkipped := rep.Skipped; nodeSkipped > 0 {
		expected -= nodeSkipped
	}
	if rep.Passed != expected {
		t.Fatalf("expected %d passed (skipped %d), got %d passed:\n%s", expected, rep.Skipped, rep.Passed, buf.String())
	}
}

func TestRun_dualClient_comparePath(t *testing.T) {
	t.Setenv("SIMULITH_VERIFY_LAMBDA_ROLE_ARN", "arn:aws:iam::000000000000:role/simulith-verify")

	awsSrv := testSimulithServer(t)
	simSrv := testSimulithServer(t)

	newClient := func(ctx context.Context, region, endpoint string) (*awslambda.Client, error) {
		return verifylambda.NewSimulithClient(ctx, region, endpoint)
	}

	rep, err := verifylambda.Run(context.Background(), verifylambda.Options{
		SimulithEndpoint:     simSrv.URL,
		SkipAWS:              false,
		SkipAWSCleanup:       true,
		DisableStrictCleanup: true,
		Output:               io.Discard,
		NewAWSClient: func(ctx context.Context, region string) (*awslambda.Client, error) {
			return newClient(ctx, region, awsSrv.URL)
		},
		NewSimulithClient: newClient,
		NewAWSSQSClient: func(ctx context.Context, region string) (*sqs.Client, error) {
			return verifysqs.NewSimulithClient(ctx, region, awsSrv.URL)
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

	rep, err := verifylambda.Run(context.Background(), verifylambda.Options{
		SimulithEndpoint: srv.URL,
		SkipAWS:          true,
		Filter:           "list-functions",
		Output:           io.Discard,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(rep.Results) != 1 || rep.Results[0].Name != "list-functions-after-create" {
		t.Fatalf("unexpected results: %+v", rep.Results)
	}
}
