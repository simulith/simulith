package lambda

import (
	"context"
	"os"
	"os/exec"
)

// CommandRunner abstracts subprocess and filesystem ops for invoke (testable).
type CommandRunner interface {
	LookPath(file string) (string, error)
	CommandContext(ctx context.Context, name string, arg ...string) *exec.Cmd
	MkdirTemp(dir, pattern string) (string, error)
	RemoveAll(path string) error
}

// OSExecutor runs real OS commands.
type OSExecutor struct{}

func (OSExecutor) LookPath(file string) (string, error) {
	return exec.LookPath(file)
}

func (OSExecutor) CommandContext(ctx context.Context, name string, arg ...string) *exec.Cmd {
	return exec.CommandContext(ctx, name, arg...)
}

func (OSExecutor) MkdirTemp(dir, pattern string) (string, error) {
	return os.MkdirTemp(dir, pattern)
}

func (OSExecutor) RemoveAll(path string) error {
	return os.RemoveAll(path)
}
