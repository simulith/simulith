package cli

import (
	"context"
	"fmt"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
	"github.com/spf13/cobra"
)

var resetFlags struct {
	configPath string
}

var resetCmd = &cobra.Command{
	Use:   "reset",
	Short: "Clear local DynamoDB and SQS state",
	Long:  "Deletes all DynamoDB table metadata, items, and SQS queue/message rows from the configured SQLite state store. Stop a running server before reset if it holds the database open.",
	RunE:  runReset,
}

func initReset() {
	resetCmd.SilenceUsage = true
	resetCmd.Flags().StringVar(&resetFlags.configPath, "config", "", "Path to config YAML file")
}

func runReset(_ *cobra.Command, _ []string) error {
	cfg, err := config.Resolve(config.Options{ConfigPath: resetFlags.configPath})
	if err != nil {
		return err
	}

	store, err := state.OpenSQLite(cfg.State)
	if err != nil {
		return fmt.Errorf("open state store: %w", err)
	}
	defer func() { _ = store.Close() }()

	if err := store.ResetLocalState(context.Background()); err != nil {
		return fmt.Errorf("reset local state: %w", err)
	}
	return nil
}

// ResetResetFlags clears package-level reset flag storage between tests.
func ResetResetFlags() {
	resetFlags = struct {
		configPath string
	}{}
}
