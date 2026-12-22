package sqs_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/runtime"
	verifysqs "github.com/simulith/simulith/runtime/internal/verify/sqs"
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
	report, err := verifysqs.Run(context.Background(), verifysqs.Options{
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
	if report.Passed != 14 {
		t.Fatalf("expected 13 passed, got %d", report.Passed)
	}
}

func TestRun_dualClient_comparePath(t *testing.T) {
	awsSrv := testSimulithServer(t)
	simSrv := testSimulithServer(t)

	newClient := func(ctx context.Context, region, endpoint string) (*sqs.Client, error) {
		return verifysqs.NewSimulithClient(ctx, region, endpoint)
	}

	report, err := verifysqs.Run(context.Background(), verifysqs.Options{
		SimulithEndpoint:     simSrv.URL,
		SkipAWS:              false,
		AWSParityUsesRealAWS: false,
		SkipAWSCleanup:       true,
		DisableStrictCleanup: true,
		Output:               io.Discard,
		NewAWSClient: func(ctx context.Context, region string) (*sqs.Client, error) {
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
	if report.Passed != 14 {
		t.Fatalf("expected 13 passed, got %d", report.Passed)
	}
}

func TestRun_filterSubset(t *testing.T) {
	srv := testSimulithServer(t)

	report, err := verifysqs.Run(context.Background(), verifysqs.Options{
		SimulithEndpoint: srv.URL,
		SkipAWS:          true,
		Filter:           "create-get",
		Output:           io.Discard,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(report.Results) != 1 || report.Results[0].Name != "create-get-queue-url" {
		t.Fatalf("unexpected results: %+v", report.Results)
	}
}

func TestRun_recordRequiresAWS(t *testing.T) {
	_, err := verifysqs.Run(context.Background(), verifysqs.Options{
		SkipAWS:        true,
		RecordFixtures: t.TempDir(),
	})
	if err == nil || !strings.Contains(err.Error(), "omit --skip-aws") {
		t.Fatalf("got %v", err)
	}
}

func TestRun_recordThenReplay(t *testing.T) {
	awsSrv := testSimulithServer(t)
	simSrv := testSimulithServer(t)
	dir := t.TempDir()

	newClient := func(ctx context.Context, region, endpoint string) (*sqs.Client, error) {
		return verifysqs.NewSimulithClient(ctx, region, endpoint)
	}
	report, err := verifysqs.Run(context.Background(), verifysqs.Options{
		SimulithEndpoint:     simSrv.URL,
		RecordFixtures:       dir,
		SkipAWSCleanup:       true,
		DisableStrictCleanup: true,
		Output:               io.Discard,
		NewAWSClient: func(ctx context.Context, region string) (*sqs.Client, error) {
			return newClient(ctx, region, awsSrv.URL)
		},
		NewSimulithClient: newClient,
	})
	if err != nil {
		t.Fatalf("record: %v", err)
	}
	if report.FailedAny() {
		t.Fatalf("record failed: %+v", report.Results)
	}
	n := 0
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range entries {
		if strings.HasSuffix(ent.Name(), ".json") {
			n++
		}
	}
	if n != 7 {
		t.Fatalf("recorded %d fixtures, want 7", n)
	}

	replaySrv := testSimulithServer(t)
	replay, err := verifysqs.Run(context.Background(), verifysqs.Options{
		SimulithEndpoint: replaySrv.URL,
		ReplayFixtures:   dir,
		Output:           io.Discard,
	})
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if replay.FailedAny() || replay.Passed != 14 {
		t.Fatalf("replay passed=%d failed=%d %+v", replay.Passed, replay.Failed, replay.Results)
	}
}

func committedSQSFixtures(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "testdata", "parity-fixtures", "sqs")
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("committed fixtures: %v", err)
	}
	return dir
}

func TestRun_replayCommittedFixturesAfterSkipAWS(t *testing.T) {
	srv := testSimulithServer(t)
	dir := committedSQSFixtures(t)

	var skipBuf bytes.Buffer
	skip, err := verifysqs.Run(context.Background(), verifysqs.Options{
		SimulithEndpoint: srv.URL,
		SkipAWS:          true,
		Output:           &skipBuf,
	})
	if err != nil {
		t.Fatalf("skip-aws: %v", err)
	}
	if skip.FailedAny() || skip.Passed != 14 {
		t.Fatalf("skip-aws passed=%d failed=%d\n%s", skip.Passed, skip.Failed, skipBuf.String())
	}

	var replayBuf bytes.Buffer
	replay, err := verifysqs.Run(context.Background(), verifysqs.Options{
		SimulithEndpoint: srv.URL,
		ReplayFixtures:   dir,
		Output:           &replayBuf,
	})
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if replay.FailedAny() || replay.Passed != 14 {
		t.Fatalf("replay passed=%d failed=%d\n%s", replay.Passed, replay.Failed, replayBuf.String())
	}
	t.Log(replayBuf.String())
}

func TestRun_replayDetectsDrift(t *testing.T) {
	dir := t.TempDir()
	body := `{
  "schema": 1,
  "service": "sqs",
  "scenario": "create-get-queue-url",
  "source": "aws",
  "steps": [{"op": "GetQueueUrl", "body": {"QueueUrl": "https://sqs.us-east-1.amazonaws.com/123456789012/not-the-queue"}}]
}
`
	if err := os.WriteFile(filepath.Join(dir, "create-get-queue-url.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := testSimulithServer(t)
	var buf bytes.Buffer
	report, err := verifysqs.Run(context.Background(), verifysqs.Options{
		SimulithEndpoint: srv.URL,
		ReplayFixtures:   dir,
		Filter:           "create-get",
		Output:           &buf,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !report.FailedAny() {
		t.Fatalf("expected drift to fail:\n%s", buf.String())
	}
}
