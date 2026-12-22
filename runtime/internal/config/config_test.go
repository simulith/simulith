package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
)

func TestResolve_authEnvValidationRequiresCredentials(t *testing.T) {
	t.Setenv("SIMULITH_HOST", "")
	t.Setenv("SIMULITH_PORT", "")
	t.Setenv("SIMULITH_LOG_LEVEL", "")
	t.Setenv("SIMULITH_VALIDATE_SIGV4", "true")
	t.Setenv("SIMULITH_AWS_ACCESS_KEY_ID", "")
	t.Setenv("SIMULITH_AWS_SECRET_ACCESS_KEY", "")

	_, err := config.Resolve(config.Options{})
	if err == nil {
		t.Fatal("expected error when validation enabled without credentials")
	}
}

func TestResolve_authEnvStrictMode(t *testing.T) {
	t.Setenv("SIMULITH_HOST", "")
	t.Setenv("SIMULITH_PORT", "")
	t.Setenv("SIMULITH_LOG_LEVEL", "")
	t.Setenv("SIMULITH_VALIDATE_SIGV4", "true")
	t.Setenv("SIMULITH_AWS_ACCESS_KEY_ID", "test")
	t.Setenv("SIMULITH_AWS_SECRET_ACCESS_KEY", "secret")

	cfg, err := config.Resolve(config.Options{})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !cfg.Auth.ValidateSignatures {
		t.Fatal("expected validation enabled")
	}
	if cfg.Auth.AccessKeyID != "test" {
		t.Fatalf("unexpected access key %q", cfg.Auth.AccessKeyID)
	}
}

func TestResolve_defaults(t *testing.T) {
	t.Setenv("SIMULITH_HOST", "")
	t.Setenv("SIMULITH_PORT", "")
	t.Setenv("SIMULITH_LOG_LEVEL", "")
	t.Setenv("SIMULITH_VALIDATE_SIGV4", "")
	t.Setenv("SIMULITH_AWS_ACCESS_KEY_ID", "")
	t.Setenv("SIMULITH_AWS_SECRET_ACCESS_KEY", "")

	cfg, err := config.Resolve(config.Options{})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if cfg.ListenAddr() != "127.0.0.1:4566" {
		t.Fatalf("expected 127.0.0.1:4566, got %q", cfg.ListenAddr())
	}
	if cfg.Auth.ValidateSignatures {
		t.Fatal("expected validation disabled by default")
	}
	if cfg.State.Driver != "sqlite" {
		t.Fatalf("expected sqlite driver, got %q", cfg.State.Driver)
	}
	if cfg.State.Path != config.DefaultStatePath {
		t.Fatalf("expected default state path, got %q", cfg.State.Path)
	}
}

func TestResolve_envOverridesDefaults(t *testing.T) {
	t.Setenv("SIMULITH_HOST", "0.0.0.0")
	t.Setenv("SIMULITH_PORT", "8787")
	t.Setenv("SIMULITH_LOG_LEVEL", "")

	cfg, err := config.Resolve(config.Options{})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if cfg.ListenAddr() != "0.0.0.0:8787" {
		t.Fatalf("expected 0.0.0.0:8787, got %q", cfg.ListenAddr())
	}
}

func TestResolve_fileThenEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := "server:\n  host: 10.0.0.1\n  port: 9000\nlogging:\n  level: info\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("SIMULITH_HOST", "")
	t.Setenv("SIMULITH_PORT", "4566")
	t.Setenv("SIMULITH_LOG_LEVEL", "")

	cfg, err := config.Resolve(config.Options{ConfigPath: path})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if cfg.ListenAddr() != "10.0.0.1:4566" {
		t.Fatalf("env should override file port, got %q", cfg.ListenAddr())
	}
}

func TestResolve_flagsOverrideEnv(t *testing.T) {
	t.Setenv("SIMULITH_HOST", "0.0.0.0")
	t.Setenv("SIMULITH_PORT", "8787")
	t.Setenv("SIMULITH_LOG_LEVEL", "")

	cfg, err := config.Resolve(config.Options{
		HostFlagSet: true,
		HostFlag:    "127.0.0.1",
		PortFlagSet: true,
		PortFlag:    "9999",
	})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if cfg.ListenAddr() != "127.0.0.1:9999" {
		t.Fatalf("flags should win, got %q", cfg.ListenAddr())
	}
}

func TestResolve_invalidLoggingLevelInFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := "server:\n  host: 127.0.0.1\n  port: 4566\nlogging:\n  level: verbose\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("SIMULITH_HOST", "")
	t.Setenv("SIMULITH_PORT", "")
	t.Setenv("SIMULITH_LOG_LEVEL", "")

	_, err := config.Resolve(config.Options{ConfigPath: path})
	if err == nil {
		t.Fatal("expected error for invalid logging level")
	}
}

func TestResolve_missingExplicitConfigFile(t *testing.T) {
	t.Setenv("SIMULITH_HOST", "")
	t.Setenv("SIMULITH_PORT", "")
	t.Setenv("SIMULITH_LOG_LEVEL", "")

	_, err := config.Resolve(config.Options{ConfigPath: "/no/such/config.yaml"})
	if err == nil {
		t.Fatal("expected error for missing config file")
	}
}

func TestResolve_autoLoadConfigFile(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	content := "server:\n  host: 192.168.1.10\n  port: 4566\nlogging:\n  level: info\n"
	if err := os.WriteFile(config.AutoConfigFile, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("SIMULITH_HOST", "")
	t.Setenv("SIMULITH_PORT", "")
	t.Setenv("SIMULITH_LOG_LEVEL", "")

	cfg, err := config.Resolve(config.Options{})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if cfg.Host != "192.168.1.10" {
		t.Fatalf("expected auto-loaded host, got %q", cfg.Host)
	}
}
