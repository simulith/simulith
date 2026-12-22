package cli

import (
	"fmt"

	"github.com/simulith/simulith/runtime/internal/verify/report"
	"github.com/spf13/cobra"
)

// Build metadata. Defaults apply to local/dev builds (`go build`, `go run`);
// release builds override these via -ldflags -X github.com/simulith/simulith/runtime/cli.<var>.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print Simulith version, commit and build date",
	Args:  cobra.NoArgs,
	RunE:  runVersion,
}

func initVersion() {
	versionCmd.SilenceUsage = true
	report.SetBuildMeta(version, commit)
}

func runVersion(cmd *cobra.Command, _ []string) error {
	_, err := fmt.Fprintf(cmd.OutOrStdout(), "simulith %s (commit %s, built %s)\n", version, commit, date)
	return err
}

// Version returns the build version string for callers and tests.
func Version() string { return version }
