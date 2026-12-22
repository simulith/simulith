package lambda

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayerPythonEnvPaths_sitePackages(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sitePkg := filepath.Join(dir, "python", "lib", "python3.12", "site-packages")
	if err := os.MkdirAll(sitePkg, 0o755); err != nil {
		t.Fatal(err)
	}
	env := layerPythonEnvPaths(dir)
	if len(env) != 1 {
		t.Fatalf("env = %v, want 1 entry", env)
	}
	if !strings.HasPrefix(env[0], "PYTHONPATH=") || !strings.Contains(env[0], sitePkg) {
		t.Fatalf("got %q, want PYTHONPATH containing %q", env[0], sitePkg)
	}
}

func TestLayerPythonEnvPaths_empty(t *testing.T) {
	t.Parallel()
	if got := layerPythonEnvPaths(t.TempDir()); got != nil {
		t.Fatalf("expected nil, got %v", got)
	}
}
