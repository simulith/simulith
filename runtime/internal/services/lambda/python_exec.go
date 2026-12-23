package lambda

import (
	"context"
	"errors"
	goruntime "runtime"
	"time"
)

// lookPythonExecutable returns a Python interpreter that can run `-c pass`.
// On Windows, `python` is tried after `python3` because many installs only expose that name.
func lookPythonExecutable(runner CommandRunner) (string, error) {
	names := []string{"python3"}
	if goruntime.GOOS == "windows" {
		names = append(names, "python")
	}
	for _, name := range names {
		p, err := runner.LookPath(name)
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err = runner.CommandContext(ctx, p, "-c", "pass").Run()
		cancel()
		if err == nil {
			return p, nil
		}
	}
	return "", errors.New("python3 runtime not available on PATH")
}

// pythonOnPATH reports whether lookPythonExecutable would succeed.
func pythonOnPATH() bool {
	_, err := lookPythonExecutable(OSExecutor{})
	return err == nil
}