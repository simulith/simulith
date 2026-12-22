package cli_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/cli"
)

func TestVersionCommand_printsBuildInfo(t *testing.T) {
	var out bytes.Buffer
	cmd := cli.RootCommand()
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"version"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("version: %v", err)
	}

	got := out.String()
	if !strings.HasPrefix(got, "simulith ") {
		t.Fatalf("stdout = %q, want it to start with the version line", got)
	}
	if !strings.Contains(got, cli.Version()) {
		t.Fatalf("stdout = %q, want it to contain version %q", got, cli.Version())
	}
}
