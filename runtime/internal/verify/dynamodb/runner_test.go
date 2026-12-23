package dynamodb_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/runtime"
	verifydynamodb "github.com/simulith/simulith/runtime/internal/verify/dynamodb"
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
	report, err := verifydynamodb.Run(context.Background(), verifydynamodb.Options{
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
	if report.Passed != 7 {
		t.Fatalf("expected 7 passed, got %d", report.Passed)
	}
	assertNoVerifyTables(t, srv.URL)
}

func assertNoVerifyTables(t *testing.T, endpoint string) {
	t.Helper()

	client, err := verifydynamodb.NewSimulithClient(context.Background(), "us-east-1", endpoint)
	if err != nil {
		t.Fatalf("NewSimulithClient: %v", err)
	}
	out, err := client.ListTables(context.Background(), &dynamodb.ListTablesInput{})
	if err != nil {
		t.Fatalf("ListTables: %v", err)
	}
	for _, name := range out.TableNames {
		if strings.HasPrefix(name, "simulith-verify-") {
			t.Fatalf("orphan verify table %q", name)
		}
	}
}

func TestRun_dualClient_comparePath(t *testing.T) {
	awsSrv := testSimulithServer(t)
	simSrv := testSimulithServer(t)

	newClient := func(ctx context.Context, region, endpoint string) (*dynamodb.Client, error) {
		return verifydynamodb.NewSimulithClient(ctx, region, endpoint)
	}

	report, err := verifydynamodb.Run(context.Background(), verifydynamodb.Options{
		SimulithEndpoint:     simSrv.URL,
		SkipAWS:              false,
		SkipAWSCleanup:       true,
		DisableStrictCleanup: true,
		Output:               io.Discard,
		NewAWSClient: func(ctx context.Context, region string) (*dynamodb.Client, error) {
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
	if report.Passed != 7 {
		t.Fatalf("expected 7 passed, got %d", report.Passed)
	}
	assertNoVerifyTables(t, simSrv.URL)
}

func TestRun_filterSubset(t *testing.T) {
	srv := testSimulithServer(t)

	report, err := verifydynamodb.Run(context.Background(), verifydynamodb.Options{
		SimulithEndpoint: srv.URL,
		SkipAWS:          true,
		Filter:           "put-get",
		Output:           io.Discard,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(report.Results) != 1 || report.Results[0].Name != "put-get-item" {
		t.Fatalf("unexpected results: %+v", report.Results)
	}
	assertNoVerifyTables(t, srv.URL)
}

func TestRun_filterExtended_allExtendedPass(t *testing.T) {
	srv := testSimulithServer(t)

	report, err := verifydynamodb.Run(context.Background(), verifydynamodb.Options{
		SimulithEndpoint: srv.URL,
		SkipAWS:          true,
		Filter:           "extended",
		Output:           io.Discard,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.FailedAny() {
		t.Fatalf("expected all extended pass, got %d failed: %+v", report.Failed, report.Results)
	}
	if report.Passed != 15 {
		t.Fatalf("expected 15 extended passed, got %d", report.Passed)
	}
	assertNoVerifyTables(t, srv.URL)
}

func TestRun_filterListTables(t *testing.T) {
	srv := testSimulithServer(t)

	report, err := verifydynamodb.Run(context.Background(), verifydynamodb.Options{
		SimulithEndpoint: srv.URL,
		SkipAWS:          true,
		Filter:           "list-tables",
		Output:           io.Discard,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(report.Results) != 1 || report.Results[0].Name != "list-tables" || !report.Results[0].Passed {
		t.Fatalf("unexpected results: %+v", report.Results)
	}
}
