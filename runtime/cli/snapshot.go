package cli

import (
	"context"
	"fmt"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/snapshot"
	"github.com/simulith/simulith/runtime/internal/state"
	"github.com/spf13/cobra"
)

var snapshotFlags struct {
	configPath string
	file       string
	noReset    bool
}

var snapshotCmd = &cobra.Command{
	Use:   "snapshot",
	Short: "Save and restore local state snapshots",
	Long:  "Export or import full DynamoDB + SQS SQLite state as JSON. Stop a running server before save/restore if it holds the database open.",
}

var snapshotSaveCmd = &cobra.Command{
	Use:   "save",
	Short: "Export local state to a snapshot file",
	RunE:  runSnapshotSave,
}

var snapshotRestoreCmd = &cobra.Command{
	Use:   "restore",
	Short: "Import a snapshot file into local state",
	RunE:  runSnapshotRestore,
}

func initSnapshot() {
	snapshotCmd.SilenceUsage = true
	snapshotSaveCmd.SilenceUsage = true
	snapshotRestoreCmd.SilenceUsage = true

	snapshotSaveCmd.Flags().StringVar(&snapshotFlags.configPath, "config", "", "Path to config YAML file")
	snapshotSaveCmd.Flags().StringVar(&snapshotFlags.file, "file", "", "Snapshot output path (default: .simulith/snapshots/snapshot.json)")

	snapshotRestoreCmd.Flags().StringVar(&snapshotFlags.configPath, "config", "", "Path to config YAML file")
	snapshotRestoreCmd.Flags().StringVar(&snapshotFlags.file, "file", "", "Snapshot file to restore (required)")
	snapshotRestoreCmd.Flags().BoolVar(&snapshotFlags.noReset, "no-reset", false, "Skip pre-clear of DynamoDB and SQS state before restore")

	snapshotCmd.AddCommand(snapshotSaveCmd)
	snapshotCmd.AddCommand(snapshotRestoreCmd)
}

func runSnapshotSave(_ *cobra.Command, _ []string) error {
	cfg, err := config.Resolve(config.Options{ConfigPath: snapshotFlags.configPath})
	if err != nil {
		return err
	}

	store, err := state.OpenSQLite(cfg.State)
	if err != nil {
		return fmt.Errorf("open state store: %w", err)
	}
	defer func() { _ = store.Close() }()

	doc, err := snapshot.Export(context.Background(), store)
	if err != nil {
		return fmt.Errorf("export snapshot: %w", err)
	}

	path := snapshotFlags.file
	if path == "" {
		path = snapshot.DefaultFilePath
	}
	if err := snapshot.WriteFile(path, doc); err != nil {
		return fmt.Errorf("write snapshot: %w", err)
	}
	return nil
}

func runSnapshotRestore(_ *cobra.Command, _ []string) error {
	if snapshotFlags.file == "" {
		return fmt.Errorf("--file is required")
	}

	cfg, err := config.Resolve(config.Options{ConfigPath: snapshotFlags.configPath})
	if err != nil {
		return err
	}

	doc, err := snapshot.ReadFile(snapshotFlags.file)
	if err != nil {
		return err
	}

	store, err := state.OpenSQLite(cfg.State)
	if err != nil {
		return fmt.Errorf("open state store: %w", err)
	}
	defer func() { _ = store.Close() }()

	if err := snapshot.Restore(context.Background(), store, doc, snapshot.RestoreOptions{
		NoReset: snapshotFlags.noReset,
	}); err != nil {
		return fmt.Errorf("restore snapshot: %w", err)
	}
	return nil
}

// ResetSnapshotFlags clears package-level snapshot flag storage between tests.
func ResetSnapshotFlags() {
	snapshotFlags = struct {
		configPath string
		file       string
		noReset    bool
	}{}
}
