package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/simulith/simulith/runtime/cli"
	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestRootCommand_help(t *testing.T) {
	cmd := cli.RootCommand()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetErr(buf)
	cmd.SetArgs([]string{"--help"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute help: %v", err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("start")) {
		t.Fatalf("help should mention start subcommand")
	}
	if !bytes.Contains(buf.Bytes(), []byte("reset")) {
		t.Fatalf("help should mention reset subcommand")
	}
	if !bytes.Contains(buf.Bytes(), []byte("seed")) {
		t.Fatalf("help should mention seed subcommand")
	}
	if !bytes.Contains(buf.Bytes(), []byte("snapshot")) {
		t.Fatalf("help should mention snapshot subcommand")
	}
	if !bytes.Contains(buf.Bytes(), []byte("verify")) {
		t.Fatalf("help should mention verify subcommand")
	}
}

func TestStartCommand_invalidConfig(t *testing.T) {
	cli.ResetStartFlags()
	cmd := cli.RootCommand()
	cmd.SetArgs([]string{"start", "--config", "/no/such/file.yaml"})

	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error for missing config file")
	}
}

func TestStartCommand_flagPrecedence(t *testing.T) {
	cli.ResetStartFlags()
	t.Setenv("SIMULITH_HOST", "0.0.0.0")
	t.Setenv("SIMULITH_PORT", "8787")
	t.Setenv("SIMULITH_LOG_LEVEL", "")

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("server:\n  host: 10.0.0.1\n  port: 9000\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Resolve(config.Options{
		ConfigPath:  path,
		HostFlagSet: true,
		HostFlag:    "127.0.0.1",
		PortFlagSet: true,
		PortFlag:    "7777",
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if cfg.ListenAddr() != "127.0.0.1:7777" {
		t.Fatalf("expected flag precedence, got %q", cfg.ListenAddr())
	}
}

func TestRootCommand_defaultIsStart(t *testing.T) {
	cmd := cli.RootCommand()
	if cmd.RunE == nil {
		t.Fatal("root command should run start by default")
	}
}

func TestResetCommand_clearsState(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "state.db")
	t.Setenv("SIMULITH_STATE_PATH", dbPath)
	t.Setenv("SIMULITH_HOST", "")
	t.Setenv("SIMULITH_PORT", "")

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: dbPath})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	if err := store.PutTable(context.Background(), "Demo", []byte(`{}`)); err != nil {
		t.Fatalf("PutTable: %v", err)
	}
	if err := store.PutQueue(context.Background(), "q1", "http://127.0.0.1:4566/000000000000/q1", nil); err != nil {
		t.Fatalf("PutQueue: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	cmd := cli.RootCommand()
	cmd.SetArgs([]string{"reset"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("reset: %v", err)
	}

	store2, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: dbPath})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { _ = store2.Close() })

	if _, err := store2.GetTable(context.Background(), "Demo"); err != state.ErrTableNotFound {
		t.Fatalf("expected empty dynamodb store, got %v", err)
	}
	if _, err := store2.GetQueue(context.Background(), "q1"); err != state.ErrQueueNotFound {
		t.Fatalf("expected empty sqs store, got %v", err)
	}
}

func TestSeedCommand_loadsFixture(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetSeedFlags()

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "state.db")
	t.Setenv("SIMULITH_STATE_PATH", dbPath)
	t.Setenv("SIMULITH_HOST", "")
	t.Setenv("SIMULITH_PORT", "")

	cmd := cli.RootCommand()
	cmd.SetArgs([]string{"seed"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("seed: %v", err)
	}

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: dbPath})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if _, err := store.GetTable(context.Background(), "Demo"); err != nil {
		t.Fatalf("expected Demo table, got %v", err)
	}
	if _, err := store.GetQueue(context.Background(), "demo-queue"); err != nil {
		t.Fatalf("expected demo-queue, got %v", err)
	}
}

func TestSnapshotCommand_saveAndRestore(t *testing.T) {
	cli.ResetStartFlags()
	cli.ResetResetFlags()
	cli.ResetSeedFlags()
	cli.ResetSnapshotFlags()

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "state.db")
	snapPath := filepath.Join(dir, "checkpoint.json")
	t.Setenv("SIMULITH_STATE_PATH", dbPath)
	t.Setenv("SIMULITH_HOST", "")
	t.Setenv("SIMULITH_PORT", "")

	root := cli.RootCommand()
	root.SetArgs([]string{"seed"})
	if err := root.Execute(); err != nil {
		t.Fatalf("seed: %v", err)
	}

	cli.ResetSnapshotFlags()
	root = cli.RootCommand()
	root.SetArgs([]string{"snapshot", "save", "--file", snapPath})
	if err := root.Execute(); err != nil {
		t.Fatalf("snapshot save: %v", err)
	}
	if _, err := os.Stat(snapPath); err != nil {
		t.Fatalf("snapshot file: %v", err)
	}

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: dbPath})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	if err := store.ResetLocalState(context.Background()); err != nil {
		t.Fatalf("ResetLocalState: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	cli.ResetSnapshotFlags()
	root = cli.RootCommand()
	root.SetArgs([]string{"snapshot", "restore", "--file", snapPath})
	if err := root.Execute(); err != nil {
		t.Fatalf("snapshot restore: %v", err)
	}

	store2, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: dbPath})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { _ = store2.Close() })

	if _, err := store2.GetTable(context.Background(), "Demo"); err != nil {
		t.Fatalf("expected Demo table after restore, got %v", err)
	}
	if _, err := store2.GetQueue(context.Background(), "demo-queue"); err != nil {
		t.Fatalf("expected demo-queue after restore, got %v", err)
	}
}

func TestSnapshotRestoreCommand_requiresFile(t *testing.T) {
	cli.ResetSnapshotFlags()
	cmd := cli.RootCommand()
	cmd.SetArgs([]string{"snapshot", "restore"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when --file omitted")
	}
}
