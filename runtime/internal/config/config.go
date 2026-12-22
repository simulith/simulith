package config

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	DefaultHost         = "127.0.0.1"
	DefaultPort         = "4566"
	DefaultLogLevel     = slog.LevelInfo
	DefaultRegion       = "us-east-1"
	DefaultStateDriver  = "sqlite"
	DefaultStatePath    = "./.simulith/state.db"
	AutoConfigFile      = "config.yaml"
)

// Runtime holds resolved settings for the HTTP runtime.
type Runtime struct {
	Host     string
	Port     string
	LogLevel slog.Level
	Auth     Auth
	State    State
}

// State holds local persistence settings.
type State struct {
	Driver string
	Path   string
}

// Auth holds optional SigV4 validation settings.
type Auth struct {
	ValidateSignatures bool
	AccessKeyID        string
	SecretAccessKey    string
	Region             string
}

// Options captures CLI inputs before precedence merge.
type Options struct {
	ConfigPath  string
	HostFlag    string
	PortFlag    string
	HostFlagSet bool
	PortFlagSet bool
}

type fileConfig struct {
	Server  serverFile  `yaml:"server"`
	Logging loggingFile `yaml:"logging"`
	Auth    authFile    `yaml:"auth"`
	State   stateFile   `yaml:"state"`
}

type serverFile struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

type loggingFile struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

type authFile struct {
	ValidateSignatures bool   `yaml:"validate_signatures"`
	AccessKeyID        string `yaml:"access_key_id"`
	SecretAccessKey    string `yaml:"secret_access_key"`
	Region             string `yaml:"region"`
}

type stateFile struct {
	Driver string `yaml:"driver"`
	Path   string `yaml:"path"`
}

// Resolve merges configuration using precedence: flags > env > file > defaults.
func Resolve(opts Options) (Runtime, error) {
	cfg := Runtime{
		Host:     DefaultHost,
		Port:     DefaultPort,
		LogLevel: DefaultLogLevel,
		Auth: Auth{
			Region: DefaultRegion,
		},
		State: State{
			Driver: DefaultStateDriver,
			Path:   DefaultStatePath,
		},
	}

	path, err := configFilePath(opts.ConfigPath)
	if err != nil {
		return Runtime{}, err
	}
	if path != "" {
		if err := applyFile(&cfg, path); err != nil {
			return Runtime{}, err
		}
	}

	if err := applyEnv(&cfg); err != nil {
		return Runtime{}, err
	}

	if opts.HostFlagSet {
		cfg.Host = opts.HostFlag
	}
	if opts.PortFlagSet {
		cfg.Port = opts.PortFlag
	}

	if err := validateRuntime(cfg); err != nil {
		return Runtime{}, err
	}

	return cfg, nil
}

func configFilePath(explicit string) (string, error) {
	if explicit != "" {
		if _, err := os.Stat(explicit); err != nil {
			return "", fmt.Errorf("config file not found: %s", explicit)
		}
		return explicit, nil
	}

	if _, err := os.Stat(AutoConfigFile); err == nil {
		return AutoConfigFile, nil
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("stat config file: %w", err)
	}

	return "", nil
}

func applyFile(cfg *Runtime, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config file: %w", err)
	}

	var file fileConfig
	if err := yaml.Unmarshal(data, &file); err != nil {
		return fmt.Errorf("parse config file: %w", err)
	}

	if file.Server.Host != "" {
		cfg.Host = file.Server.Host
	}
	if file.Server.Port != 0 {
		cfg.Port = strconv.Itoa(file.Server.Port)
	}
	if file.Logging.Level != "" {
		level, err := ParseLogLevel(file.Logging.Level)
		if err != nil {
			return err
		}
		cfg.LogLevel = level
	}

	if file.Auth.ValidateSignatures {
		cfg.Auth.ValidateSignatures = true
	}
	if file.Auth.AccessKeyID != "" {
		cfg.Auth.AccessKeyID = file.Auth.AccessKeyID
	}
	if file.Auth.SecretAccessKey != "" {
		cfg.Auth.SecretAccessKey = file.Auth.SecretAccessKey
	}
	if file.Auth.Region != "" {
		cfg.Auth.Region = file.Auth.Region
	}
	if file.State.Driver != "" {
		cfg.State.Driver = file.State.Driver
	}
	if file.State.Path != "" {
		cfg.State.Path = file.State.Path
	}

	return nil
}

func applyEnv(cfg *Runtime) error {
	if host := os.Getenv("SIMULITH_HOST"); host != "" {
		cfg.Host = host
	}
	if port := os.Getenv("SIMULITH_PORT"); port != "" {
		cfg.Port = port
	}
	if level := os.Getenv("SIMULITH_LOG_LEVEL"); level != "" {
		parsed, err := ParseLogLevel(level)
		if err != nil {
			return err
		}
		cfg.LogLevel = parsed
	}
	if v := os.Getenv("SIMULITH_VALIDATE_SIGV4"); v != "" {
		cfg.Auth.ValidateSignatures = parseBoolEnv(v)
	}
	if v := os.Getenv("SIMULITH_AWS_ACCESS_KEY_ID"); v != "" {
		cfg.Auth.AccessKeyID = v
	}
	if v := os.Getenv("SIMULITH_AWS_SECRET_ACCESS_KEY"); v != "" {
		cfg.Auth.SecretAccessKey = v
	}
	if v := os.Getenv("SIMULITH_AWS_REGION"); v != "" {
		cfg.Auth.Region = v
	}
	if v := os.Getenv("SIMULITH_STATE_PATH"); v != "" {
		cfg.State.Path = v
	}
	if v := os.Getenv("SIMULITH_STATE_DRIVER"); v != "" {
		cfg.State.Driver = v
	}
	return nil
}

func parseBoolEnv(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// ParseLogLevel maps a config string to slog.Level.
func ParseLogLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("invalid logging level %q (want debug, info, warn, or error)", raw)
	}
}

func validateRuntime(cfg Runtime) error {
	if cfg.Host == "" {
		return fmt.Errorf("server host must not be empty")
	}
	if cfg.Port == "" {
		return fmt.Errorf("server port must not be empty")
	}
	if _, err := strconv.Atoi(cfg.Port); err != nil {
		return fmt.Errorf("invalid server port %q", cfg.Port)
	}
	_ = net.JoinHostPort(cfg.Host, cfg.Port)
	if cfg.Auth.ValidateSignatures {
		if cfg.Auth.AccessKeyID == "" || cfg.Auth.SecretAccessKey == "" {
			return fmt.Errorf("auth.validate_signatures requires access_key_id and secret_access_key")
		}
	}
	if cfg.Auth.Region == "" {
		return fmt.Errorf("auth.region must not be empty")
	}
	if cfg.State.Driver == "" {
		return fmt.Errorf("state.driver must not be empty")
	}
	if cfg.State.Path == "" {
		return fmt.Errorf("state.path must not be empty")
	}
	return nil
}

// ListenAddr returns host:port for net/http Server.Addr.
func (c Runtime) ListenAddr() string {
	return net.JoinHostPort(c.Host, c.Port)
}
