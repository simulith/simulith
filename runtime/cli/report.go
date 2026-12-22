package cli

import (
	"fmt"

	"github.com/simulith/simulith/runtime/internal/verify/report"
	"github.com/spf13/cobra"
)

var reportFlags struct {
	input      string
	outputHTML string
}

var reportCmd = &cobra.Command{
	Use:   "report",
	Short: "Render compatibility reports from JSON",
	Long:  "Reads a JSON compatibility report produced by simulith verify and renders HTML plus a stdout summary.",
	RunE:  runReport,
}

func initReport() {
	reportCmd.SilenceUsage = true
	reportCmd.Flags().StringVarP(&reportFlags.input, "input", "i", "", "JSON report path (default .simulith/verify-last.json)")
	reportCmd.Flags().StringVarP(&reportFlags.outputHTML, "output-html", "o", "", "Write HTML report to this path")
}

func runReport(cmd *cobra.Command, _ []string) error {
	input := reportFlags.input
	if input == "" {
		input = report.DefaultLastReportPath
	}

	compat, err := report.ReadJSON(input)
	if err != nil {
		return fmt.Errorf("load report: %w", err)
	}

	if reportFlags.outputHTML != "" {
		if err := report.WriteHTML(reportFlags.outputHTML, compat); err != nil {
			return fmt.Errorf("write html: %w", err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "HTML report written to %s\n", reportFlags.outputHTML)
	}

	fmt.Fprintln(cmd.OutOrStdout(), report.SummaryLine(compat))
	return nil
}

// ResetReportFlags clears package-level report flag storage between tests.
func ResetReportFlags() {
	reportFlags = struct {
		input      string
		outputHTML string
	}{}
	for _, flagName := range []string{"input", "output-html"} {
		if f := reportCmd.Flags().Lookup(flagName); f != nil {
			_ = f.Value.Set("")
			f.Changed = false
		}
	}
}
