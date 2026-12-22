package apigateway_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	awsapigateway "github.com/aws/aws-sdk-go-v2/service/apigateway"
	awslambda "github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/runtime"
	verifyapigateway "github.com/simulith/simulith/runtime/internal/verify/apigateway"
	verifylambda "github.com/simulith/simulith/runtime/internal/verify/lambda"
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
	rep, err := verifyapigateway.Run(context.Background(), verifyapigateway.Options{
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
	expected := len(verifyapigateway.AllScenarios())
	if rep.Skipped > 0 {
		expected -= rep.Skipped
	}
	if rep.Passed != expected {
		t.Fatalf("expected %d passed (skipped %d), got %d passed:\n%s", expected, rep.Skipped, rep.Passed, buf.String())
	}
}

func TestRun_dualClient_comparePath(t *testing.T) {
	t.Setenv("SIMULITH_VERIFY_LAMBDA_ROLE_ARN", "arn:aws:iam::123456789012:role/simulith-verify")

	awsSrv := testSimulithServer(t)
	simSrv := testSimulithServer(t)

	newAPIGWClient := func(ctx context.Context, region, endpoint string) (*awsapigateway.Client, error) {
		return verifyapigateway.NewSimulithClient(ctx, region, endpoint)
	}
	newLambdaClient := func(ctx context.Context, region, endpoint string) (*awslambda.Client, error) {
		return verifylambda.NewSimulithClient(ctx, region, endpoint)
	}

	rep, err := verifyapigateway.Run(context.Background(), verifyapigateway.Options{
		SimulithEndpoint:     simSrv.URL,
		SkipAWS:              false,
		SkipAWSCleanup:       true,
		DisableStrictCleanup: true,
		Filter:               "lifecycle",
		Output:               io.Discard,
		NewAWSClient: func(ctx context.Context, region string) (*awsapigateway.Client, error) {
			return newAPIGWClient(ctx, region, awsSrv.URL)
		},
		NewSimulithClient: newAPIGWClient,
		NewAWSLambdaClient: func(ctx context.Context, region string) (*awslambda.Client, error) {
			return newLambdaClient(ctx, region, awsSrv.URL)
		},
		NewSimulithLambdaClient: newLambdaClient,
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

	rep, err := verifyapigateway.Run(context.Background(), verifyapigateway.Options{
		SimulithEndpoint: srv.URL,
		SkipAWS:          true,
		Filter:           "rest-api",
		Output:           io.Discard,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(rep.Results) != 1 || rep.Results[0].Name != "rest-api-crud-lifecycle" {
		t.Fatalf("unexpected results: %+v", rep.Results)
	}
}
