package ec2

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"
)

// StartOptions configures an EC2 compute sidecar (SSH) container.
type StartOptions struct {
	InstanceID        string
	ImageID           string
	PublicKey         string
	UserData          string
	DockerImage       string
	ContainerSSHPort  int
}

// Sidecar starts and stops local SSH containers for EC2 instances.
type Sidecar interface {
	Start(ctx context.Context, opts StartOptions) (hostPort int, containerName string, err error)
	Stop(ctx context.Context, containerName string) error
}

// DockerSidecar runs an OpenSSH image via the Docker CLI.
type DockerSidecar struct{}

func dockerContainerName(instanceID string) string {
	id := strings.TrimPrefix(strings.TrimSpace(instanceID), "i-")
	if id == "" {
		id = "unknown"
	}
	return "simulith-ec2-" + id
}

func sshImage() string {
	if v := strings.TrimSpace(os.Getenv("SIMULITH_EC2_SSH_IMAGE")); v != "" {
		return v
	}
	return "lscr.io/linuxserver/openssh-server:latest"
}

func sshUser() string {
	if v := strings.TrimSpace(os.Getenv("SIMULITH_EC2_SSH_USER")); v != "" {
		return v
	}
	return "ec2-user"
}

func sshPassword() string {
	if v := os.Getenv("SIMULITH_EC2_SSH_PASSWORD"); strings.TrimSpace(v) != "" {
		return v
	}
	return "simulith"
}

// Start launches an OpenSSH container mapped to a free host port (22/tcp).
func (DockerSidecar) Start(ctx context.Context, opts StartOptions) (int, string, error) {
	container := dockerContainerName(opts.InstanceID)
	if port, ok := inspectEC2SidecarHostPort(ctx, container); ok {
		return port, container, nil
	}
	hostPort, err := allocateHostPort()
	if err != nil {
		return 0, "", err
	}
	user := sshUser()
	password := sshPassword()
	img := strings.TrimSpace(opts.DockerImage)
	if img == "" {
		img = sshImage()
	}
	containerPort := opts.ContainerSSHPort
	if containerPort <= 0 {
		containerPort = 2222
	}
	_ = exec.CommandContext(ctx, "docker", "rm", "-f", container).Run()
	args := []string{
		"run", "-d",
		"--name", container,
		"-e", "PUID=1000",
		"-e", "PGID=1000",
		"-e", "TZ=UTC",
		"-e", "USER_NAME=" + user,
		"-e", "PASSWORD_ACCESS=true",
		"-e", "USER_PASSWORD=" + password,
		"-p", fmt.Sprintf("%d:%d", hostPort, containerPort),
		img,
	}
	if pk := strings.TrimSpace(opts.PublicKey); pk != "" {
		args = append(args, "-e", "PUBLIC_KEY="+pk)
	}
	cmd := exec.CommandContext(ctx, "docker", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if isDockerContainerNameConflict(err, out) {
			if port, ok := inspectEC2SidecarHostPort(ctx, container); ok {
				return port, container, nil
			}
		}
		return 0, "", fmt.Errorf("docker run: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if port, ok := inspectEC2SidecarHostPort(ctx, container); ok {
		hostPort = port
	}
	if script := strings.TrimSpace(opts.UserData); script != "" {
		if err := runSidecarUserData(ctx, container, script); err != nil {
			_ = DockerSidecar{}.Stop(ctx, container)
			return 0, "", err
		}
	}
	return hostPort, container, nil
}

func runSidecarUserData(ctx context.Context, container, script string) error {
	for attempt := 0; attempt < 12; attempt++ {
		cmd := exec.CommandContext(ctx, "docker", "exec", container, "sh", "-c", script)
		out, err := cmd.CombinedOutput()
		if err == nil {
			return nil
		}
		msg := strings.ToLower(err.Error() + " " + string(out))
		if strings.Contains(msg, "is not running") || strings.Contains(msg, "no such container") {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(500 * time.Millisecond):
				continue
			}
		}
		return fmt.Errorf("user-data exec: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return fmt.Errorf("user-data exec: container not ready")
}

func inspectEC2SidecarHostPort(ctx context.Context, containerName string) (int, bool) {
	stateCmd := exec.CommandContext(ctx, "docker", "inspect", "-f", "{{.State.Running}}", containerName)
	stateOut, err := stateCmd.Output()
	if err != nil || strings.TrimSpace(string(stateOut)) != "true" {
		return 0, false
	}
	for _, containerPort := range []string{"2222/tcp", "22/tcp"} {
		portCmd := exec.CommandContext(ctx, "docker", "inspect", "-f",
			fmt.Sprintf("{{range $p, $bindings := .NetworkSettings.Ports}}{{if eq $p \"%s\"}}{{(index $bindings 0).HostPort}}{{end}}{{end}}", containerPort),
			containerName,
		)
		portOut, err := portCmd.Output()
		if err != nil {
			continue
		}
		portStr := strings.TrimSpace(string(portOut))
		if portStr == "" {
			continue
		}
		var port int
		if _, err := fmt.Sscan(portStr, &port); err != nil || port <= 0 {
			continue
		}
		return port, true
	}
	return 0, false
}

func isDockerContainerNameConflict(err error, out []byte) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error() + " " + string(out))
	return strings.Contains(msg, "already in use") ||
		(strings.Contains(msg, "conflict") && strings.Contains(msg, "container name"))
}

// Stop removes an EC2 sidecar container.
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

// Start records the request and returns NextHostPort (default 18022).
func (m *MockSidecar) Start(_ context.Context, opts StartOptions) (int, string, error) {
	if m.StartErr != nil {
		return 0, "", m.StartErr
	}
	m.Started = append(m.Started, opts)
	port := m.NextHostPort
	if port == 0 {
		port = 18022
	}
	return port, dockerContainerName(opts.InstanceID), nil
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

var dockerLookPath = exec.LookPath

// DockerAvailable reports whether the docker CLI is on PATH.
func DockerAvailable() bool {
	_, err := dockerLookPath("docker")
	return err == nil
}

func usesDockerSidecar(sidecar Sidecar) bool {
	if sidecar == nil {
		return true
	}
	_, ok := sidecar.(DockerSidecar)
	return ok
}