package cli

import (
	"strconv"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/runtime"
	"github.com/spf13/cobra"
)

var startFlags struct {
	configPath string
	host       string
	port       int
}

// Execute runs the Simulith CLI.
func Execute() error {
	return rootCmd.Execute()
}

var rootCmd = &cobra.Command{
	Use:   "simulith",
	Short: "Simulith local AWS-compatible runtime",
	Long:  "Develop and test AWS-native applications locally with Simulith.",
	RunE:  runStart,
}

var startCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the local HTTP runtime",
	RunE:  runStart,
}

func init() {
	rootCmd.SilenceUsage = true
	startCmd.SilenceUsage = true
	initReset()
	initSeed()
	initSnapshot()
	initVerify()
	initReport()
	initVersion()

	rootCmd.AddCommand(startCmd)
	rootCmd.AddCommand(resetCmd)
	rootCmd.AddCommand(seedCmd)
	rootCmd.AddCommand(snapshotCmd)
	rootCmd.AddCommand(verifyCmd)
	rootCmd.AddCommand(reportCmd)
	rootCmd.AddCommand(versionCmd)
	addStartFlags(rootCmd)
	addStartFlags(startCmd)
}

func addStartFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&startFlags.configPath, "config", "", "Path to config YAML file")
	cmd.Flags().StringVar(&startFlags.host, "host", "", "Server bind host (overrides config and env)")
	cmd.Flags().IntVar(&startFlags.port, "port", 0, "Server bind port (overrides config and env)")
}

func runStart(cmd *cobra.Command, _ []string) error {
	opts := config.Options{ConfigPath: startFlags.configPath}
	if cmd.Flags().Changed("host") {
		opts.HostFlagSet = true
		opts.HostFlag = startFlags.host
	}
	if cmd.Flags().Changed("port") {
		opts.PortFlagSet = true
		opts.PortFlag = strconv.Itoa(startFlags.port)
	}

	cfg, err := config.Resolve(opts)
	if err != nil {
		return err
	}

	return runtime.Run(cfg)
}

// RootCommand exposes the root command for tests.
func RootCommand() *cobra.Command {
	return rootCmd
}

// ResetStartFlags clears package-level flag storage between tests.
func ResetStartFlags() {
	startFlags = struct {
		configPath string
		host       string
		port       int
	}{}
}
