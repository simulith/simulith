package state_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func openLambdaStore(t *testing.T) *state.SQLiteStore {
	t.Helper()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func sampleFn(name string) state.LambdaFunction {
	return state.LambdaFunction{
		FunctionName: name,
		FunctionArn:  "arn:aws:lambda:us-east-1:000000000000:function:" + name,
		Runtime:      "nodejs20.x",
		Handler:      "index.handler",
		Role:         "arn:aws:iam::000000000000:role/r",
		Description:  "test function",
		CodeSize:     256,
		CodeSha256:   "abc123",
		Timeout:      3,
		MemorySize:   128,
		Environment:  map[string]string{"KEY": "value"},
		State:        "Active",
		RevisionID:   "rev-001",
		LastModified: time.Date(2026, 7, 9, 12, 0, 0, 0, time.UTC),
	}
}

func TestLambda_CreateAndGet(t *testing.T) {
	s := openLambdaStore(t)
	ctx := context.Background()

	fn := sampleFn("hello")
	if err := s.CreateFunction(ctx, fn); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := s.GetFunction(ctx, "hello")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.FunctionName != fn.FunctionName {
		t.Errorf("name: got %q want %q", got.FunctionName, fn.FunctionName)
	}
	if got.Runtime != fn.Runtime {
		t.Errorf("runtime: got %q want %q", got.Runtime, fn.Runtime)
	}
	if got.Environment["KEY"] != "value" {
		t.Errorf("env KEY: got %q want %q", got.Environment["KEY"], "value")
	}
	if got.CodeSize != 256 {
		t.Errorf("code_size: got %d want 256", got.CodeSize)
	}
	if !got.LastModified.Equal(fn.LastModified) {
		t.Errorf("last_modified: got %v want %v", got.LastModified, fn.LastModified)
	}
}

func TestLambda_CreateDuplicate(t *testing.T) {
	s := openLambdaStore(t)
	ctx := context.Background()

	fn := sampleFn("dup")
	if err := s.CreateFunction(ctx, fn); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if err := s.CreateFunction(ctx, fn); !errors.Is(err, state.ErrFunctionExists) {
		t.Errorf("want ErrFunctionExists, got %v", err)
	}
}

func TestLambda_GetNotFound(t *testing.T) {
	s := openLambdaStore(t)
	ctx := context.Background()

	if _, err := s.GetFunction(ctx, "missing"); !errors.Is(err, state.ErrFunctionNotFound) {
		t.Errorf("want ErrFunctionNotFound, got %v", err)
	}
}

func TestLambda_ListFunctions(t *testing.T) {
	s := openLambdaStore(t)
	ctx := context.Background()

	for _, name := range []string{"beta", "alpha", "gamma"} {
		if err := s.CreateFunction(ctx, sampleFn(name)); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}

	fns, err := s.ListFunctions(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(fns) != 3 {
		t.Fatalf("want 3 functions, got %d", len(fns))
	}
	// ordered by name
	if fns[0].FunctionName != "alpha" || fns[1].FunctionName != "beta" || fns[2].FunctionName != "gamma" {
		t.Errorf("unexpected order: %v", []string{fns[0].FunctionName, fns[1].FunctionName, fns[2].FunctionName})
	}
}

func TestLambda_DeleteFunction(t *testing.T) {
	s := openLambdaStore(t)
	ctx := context.Background()

	fn := sampleFn("todelete")
	if err := s.CreateFunction(ctx, fn); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := s.DeleteFunction(ctx, "todelete"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := s.GetFunction(ctx, "todelete"); !errors.Is(err, state.ErrFunctionNotFound) {
		t.Errorf("after delete: want ErrFunctionNotFound, got %v", err)
	}
}

func TestLambda_DeleteNotFound(t *testing.T) {
	s := openLambdaStore(t)
	ctx := context.Background()

	if err := s.DeleteFunction(ctx, "ghost"); !errors.Is(err, state.ErrFunctionNotFound) {
		t.Errorf("want ErrFunctionNotFound, got %v", err)
	}
}

func TestLambda_DataDir_MemoryStore(t *testing.T) {
	s := openLambdaStore(t)
	dir := s.LambdaDataDir()
	if dir == "" {
		t.Fatal("LambdaDataDir should not be empty for :memory: store")
	}
	if !filepath.IsAbs(dir) {
		t.Errorf("LambdaDataDir should be absolute, got %q", dir)
	}
}

func TestLambda_EnsureLambdaLayout(t *testing.T) {
	s := openLambdaStore(t)
	ctx := context.Background()

	if err := s.EnsureLambdaLayout(ctx); err != nil {
		t.Fatalf("EnsureLambdaLayout: %v", err)
	}
}

func TestLambda_ClearLambda(t *testing.T) {
	s := openLambdaStore(t)
	ctx := context.Background()

	if err := s.CreateFunction(ctx, sampleFn("fn1")); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := s.ClearLambda(ctx); err != nil {
		t.Fatalf("clear: %v", err)
	}
	fns, err := s.ListFunctions(ctx)
	if err != nil {
		t.Fatalf("list after clear: %v", err)
	}
	if len(fns) != 0 {
		t.Errorf("want 0 functions after clear, got %d", len(fns))
	}
}

func TestLambda_PersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "state.db")

	store1, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: dbPath})
	if err != nil {
		t.Fatalf("open store1: %v", err)
	}
	ctx := context.Background()
	fn := sampleFn("persist-me")
	if err := store1.CreateFunction(ctx, fn); err != nil {
		t.Fatalf("create: %v", err)
	}
	_ = store1.Close()

	// Reopen — simulates runtime restart
	store2, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: dbPath})
	if err != nil {
		t.Fatalf("open store2: %v", err)
	}
	defer func() { _ = store2.Close() }()

	got, err := store2.GetFunction(ctx, "persist-me")
	if err != nil {
		t.Fatalf("get after reopen: %v", err)
	}
	if got.FunctionName != fn.FunctionName {
		t.Errorf("name: got %q want %q", got.FunctionName, fn.FunctionName)
	}
	if got.CodeSize != fn.CodeSize {
		t.Errorf("CodeSize: got %d want %d", got.CodeSize, fn.CodeSize)
	}
}

func TestLambda_NilEnvironment(t *testing.T) {
	s := openLambdaStore(t)
	ctx := context.Background()

	fn := sampleFn("noenv")
	fn.Environment = nil
	if err := s.CreateFunction(ctx, fn); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := s.GetFunction(ctx, "noenv")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Environment != nil {
		t.Errorf("want nil environment, got %v", got.Environment)
	}
}
