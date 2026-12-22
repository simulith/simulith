package cli_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/simulith/simulith/runtime/cli"
	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/runtime"
)

func TestVerifyDynamoDB_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "dynamodb", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify dynamodb: %v", err)
	}
}

func TestVerifySSM_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "ssm", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify ssm: %v", err)
	}
}

func TestVerifySQS_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "sqs", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify sqs: %v", err)
	}
}

func TestVerifyLambda_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "lambda", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify lambda: %v", err)
	}
}

func TestVerifyAPIGateway_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "apigateway", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify apigateway: %v", err)
	}
}

func TestVerifySecretsManager_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "secretsmanager", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify secretsmanager: %v", err)
	}
}

func TestVerifyCognito_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "cognito", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify cognito: %v", err)
	}
}

func TestVerifySES_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "ses", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify ses: %v", err)
	}
}

func TestVerifySNS_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "sns", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify sns: %v", err)
	}
}

func TestVerifyEventBridge_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "eventbridge", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify eventbridge: %v", err)
	}
}

func TestVerifyRDS_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "rds", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify rds: %v", err)
	}
}

func TestVerifyVPC_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "vpc", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify vpc: %v", err)
	}
}

func TestVerifyIAM_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "iam", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify iam: %v", err)
	}
}

func TestVerifyKMS_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "kms", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify kms: %v", err)
	}
}

func TestVerifyRoute53_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "route53", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify route53: %v", err)
	}
}

func TestVerifyACM_skipAWS(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetVerifyFlags()

	dir := t.TempDir()
	mux := http.NewServeMux()
	cfg := config.Runtime{
		Auth:  config.Auth{Region: "us-east-1"},
		State: config.State{Driver: "sqlite", Path: dir + "/state.db"},
	}
	cleanup, err := runtime.RegisterRoutes(mux, cfg, slog.Default())
	if err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	t.Cleanup(cleanup)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"verify", "acm", "--skip-aws", "--endpoint", srv.URL})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("verify acm: %v", err)
	}
}

func TestVerifyDynamoDB_missingSimulithFails(t *testing.T) {
	cli.ResetVerifyFlags()

	cmd := cli.RootCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{
		"verify", "dynamodb",
		"--skip-aws",
		"--endpoint", "http://127.0.0.1:1",
		"--filter", "missing-table",
		"--timeout", "10s",
	})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected failure when simulith unreachable")
	}
}
