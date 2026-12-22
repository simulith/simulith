package cli

import (
	"context"
	"fmt"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/seed"
	"github.com/simulith/simulith/runtime/internal/state"
	"github.com/spf13/cobra"
)

var seedFlags struct {
	configPath string
	file       string
	noReset    bool
}

var seedCmd = &cobra.Command{
	Use:   "seed",
	Short: "Load seed fixtures into local state",
	Long:  "Loads a JSON fixture into the configured SQLite state store (DynamoDB, SQS, SSM, S3, and Lambda). Stop a running server before seed if it holds the database open.",
	RunE:  runSeed,
}

func initSeed() {
	seedCmd.SilenceUsage = true
	seedCmd.Flags().StringVar(&seedFlags.configPath, "config", "", "Path to config YAML file")
	seedCmd.Flags().StringVar(&seedFlags.file, "file", "", "Path to JSON fixture (default: built-in demo profile)")
	seedCmd.Flags().BoolVar(&seedFlags.noReset, "no-reset", false, "Skip pre-clear of local state (DynamoDB, SQS, SSM) before apply")
}

func runSeed(_ *cobra.Command, _ []string) error {
	cfg, err := config.Resolve(config.Options{ConfigPath: seedFlags.configPath})
	if err != nil {
		return err
	}

	fixture, err := seed.Load(seedFlags.file)
	if err != nil {
		return err
	}

	store, err := state.OpenSQLite(cfg.State)
	if err != nil {
		return fmt.Errorf("open state store: %w", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	if !seedFlags.noReset {
		if err := seed.ClearTargets(ctx, store, seed.ClearOptions{}); err != nil {
			return fmt.Errorf("pre-clear seed targets: %w", err)
		}
	}

	if err := seed.Apply(ctx, store, fixture, seed.ApplyOptions{
		Region: cfg.Auth.Region,
		Host:   cfg.Host,
		Port:   cfg.Port,
	}); err != nil {
		return fmt.Errorf("apply seed fixture: %w", err)
	}
	return nil
}

// ResetSeedFlags clears package-level seed flag storage between tests.
func ResetSeedFlags() {
	seedFlags = struct {
		configPath string
		file       string
		noReset    bool
	}{}
}
