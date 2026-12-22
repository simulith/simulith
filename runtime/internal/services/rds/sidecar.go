package rds

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"time"
)

// StartOptions configures a Postgres sidecar container.
type StartOptions struct {
	Identifier string
	DBName     string
	Username   string
	Password   string
	Port       int
}

// Sidecar starts and stops local Postgres containers for DB instances.
type Sidecar interface {
	Start(ctx context.Context, opts StartOptions) (hostPort int, containerName string, err error)
	Stop(ctx context.Context, containerName string) error
}

// DockerSidecar runs postgres:15-alpine via the Docker CLI.
type DockerSidecar struct{}

// Start launches a Postgres container mapped to a free host port.
// If a sidecar with the same name is already running (e.g. from a local Simulith
// stack), its published host port is reused instead of recreating the container.
func (DockerSidecar) Start(ctx context.Context, opts StartOptions) (int, string, error) {
	container := dockerContainerName(opts.Identifier)
	if port, ok := inspectSidecarHostPort(ctx, container); ok {
		return port, container, nil
	}

	hostPort, err := allocateHostPort()
	if err != nil {
		return 0, "", err
	}
	internalPort := opts.Port
	if internalPort == 0 {
		internalPort = 5432
	}
	dbName := opts.DBName
	if dbName == "" {
		dbName = "postgres"
	}
	user := opts.Username
	if user == "" {
		user = "postgres"
	}
	_ = exec.CommandContext(ctx, "docker", "rm", "-f", container).Run()
	args := []string{
		"run", "-d",
		"--name", container,
		"-e", "POSTGRES_USER=" + user,
		"-e", "POSTGRES_PASSWORD=" + opts.Password,
		"-e", "POSTGRES_DB=" + dbName,
		"-p", fmt.Sprintf("%d:%d", hostPort, internalPort),
		"postgres:15-alpine",
	}
	cmd := exec.CommandContext(ctx, "docker", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if isDockerContainerNameConflict(err, out) {
			if port, ok := inspectSidecarHostPort(ctx, container); ok {
				return port, container, nil
			}
		}
		return 0, "", fmt.Errorf("docker run: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return hostPort, container, nil
}

func inspectSidecarHostPort(ctx context.Context, containerName string) (int, bool) {
	stateCmd := exec.CommandContext(ctx, "docker", "inspect", "-f", "{{.State.Running}}", containerName)
	stateOut, err := stateCmd.Output()
	if err != nil || strings.TrimSpace(string(stateOut)) != "true" {
		return 0, false
	}
	portCmd := exec.CommandContext(ctx, "docker", "inspect", "-f",
		"{{range $p, $bindings := .NetworkSettings.Ports}}{{if eq $p \"5432/tcp\"}}{{(index $bindings 0).HostPort}}{{end}}{{end}}",
		containerName,
	)
	portOut, err := portCmd.Output()
	if err != nil {
		return 0, false
	}
	portStr := strings.TrimSpace(string(portOut))
	if portStr == "" {
		return 0, false
	}
	var port int
	if _, err := fmt.Sscan(portStr, &port); err != nil || port <= 0 {
		return 0, false
	}
	return port, true
}

func isDockerContainerNameConflict(err error, out []byte) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error() + " " + string(out))
	return strings.Contains(msg, "already in use") ||
		(strings.Contains(msg, "conflict") && strings.Contains(msg, "container name"))
}

// Stop removes a Postgres sidecar container. Missing containers and in-flight
// removals are treated as success so parallel seed clears stay idempotent.
func (DockerSidecar) Stop(ctx context.Context, containerName string) error {
	if containerName == "" {
		return nil
	}
	stop := exec.CommandContext(ctx, "docker", "stop", containerName)
	_ = stop.Run()

	var lastErr error
	var lastOut string
	for attempt := 0; attempt < 8; attempt++ {
		rm := exec.CommandContext(ctx, "docker", "rm", "-f", containerName)
		out, err := rm.CombinedOutput()
		if err == nil || isDockerBenignStopError(err, out) {
			return nil
		}
		lastErr = err
		lastOut = strings.TrimSpace(string(out))
		if !isDockerRemovalInProgress(err, out) {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	if lastErr == nil {
		return nil
	}
	return fmt.Errorf("docker rm: %w: %s", lastErr, lastOut)
}

func isDockerBenignStopError(err error, out []byte) bool {
	if err == nil {
		return true
	}
	msg := strings.ToLower(err.Error() + " " + string(out))
	return strings.Contains(msg, "no such container") ||
		strings.Contains(msg, "is not running")
}

func isDockerRemovalInProgress(err error, out []byte) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error() + " " + string(out))
	return strings.Contains(msg, "already in progress")
}

// MockSidecar records lifecycle calls for unit tests without Docker.
type MockSidecar struct {
	NextHostPort int
	Started      []StartOptions
	Stopped      []string
	StartErr     error
	StopErr      error
}

// Start records the request and returns NextHostPort (default 15432).
func (m *MockSidecar) Start(_ context.Context, opts StartOptions) (int, string, error) {
	if m.StartErr != nil {
		return 0, "", m.StartErr
	}
	m.Started = append(m.Started, opts)
	port := m.NextHostPort
	if port == 0 {
		port = 15432
	}
	return port, dockerContainerName(opts.Identifier), nil
}

// Stop records the container name.
func (m *MockSidecar) Stop(_ context.Context, containerName string) error {
	if m.StopErr != nil {
		return m.StopErr
	}
	m.Stopped = append(m.Stopped, containerName)
	return nil
}

func allocateHostPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port, nil
}
