package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/murongg/unstar/internal/history"
	"github.com/spf13/cobra"
)

type restoreFlags struct {
	Yes   bool
	Limit int
}

func (a *App) restoreCommand(ctx context.Context) *cobra.Command {
	restoreFlags := restoreFlags{}
	restoreCommand := &cobra.Command{
		Use:   "restore",
		Short: "Restore repositories from cleanup history",
		Long:  "Restore repositories from cleanup history. restore history does not need a GitHub token; restore last/run re-stars repositories online and requires --yes.",
		Example: strings.Join([]string{
			"  unstar restore history",
			"  unstar restore last --yes",
			"  unstar restore run <id> --yes",
		}, "\n"),
	}

	lastCommand := &cobra.Command{
		Use:   "last",
		Short: "Re-star repositories from the last cleanup run",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runRestoreLast(ctx, restoreFlags)
		},
	}
	lastCommand.Flags().BoolVar(&restoreFlags.Yes, "yes", false, "confirm remote star restore")
	restoreCommand.AddCommand(lastCommand)

	runCommand := &cobra.Command{
		Use:   "run <id>",
		Short: "Re-star repositories from a specific cleanup run",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runRestoreRun(ctx, args[0], restoreFlags)
		},
	}
	runCommand.Flags().BoolVar(&restoreFlags.Yes, "yes", false, "confirm remote star restore")
	restoreCommand.AddCommand(runCommand)

	historyCommand := &cobra.Command{
		Use:   "history",
		Short: "Show recent cleanup runs that can be restored",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runRestoreHistory(restoreFlags)
		},
	}
	historyCommand.Flags().IntVar(&restoreFlags.Limit, "limit", 5, "number of cleanup runs to show")
	restoreCommand.AddCommand(historyCommand)

	return restoreCommand
}

func (a *App) runRestoreLast(ctx context.Context, flags restoreFlags) error {
	if !flags.Yes {
		return restoreConfirmationRequiredError()
	}
	if a.historyStore == nil {
		return fmt.Errorf("history store is not configured")
	}

	entry, err := a.historyStore.Last()
	if err != nil {
		if errors.Is(err, history.ErrNoHistory) {
			return restoreNoHistoryError()
		}
		return err
	}

	return a.restoreEntry(ctx, entry)
}

func (a *App) runRestoreRun(ctx context.Context, id string, flags restoreFlags) error {
	if !flags.Yes {
		return restoreConfirmationRequiredError()
	}
	if a.historyStore == nil {
		return fmt.Errorf("history store is not configured")
	}

	entry, err := a.historyStore.Get(id)
	if err != nil {
		if errors.Is(err, history.ErrNoHistory) {
			return restoreNoHistoryError()
		}
		if errors.Is(err, history.ErrEntryNotFound) {
			return restoreEntryNotFoundError(id)
		}
		return err
	}
	return a.restoreEntry(ctx, entry)
}

func (a *App) runRestoreHistory(flags restoreFlags) error {
	if a.historyStore == nil {
		return fmt.Errorf("history store is not configured")
	}
	entries, err := a.historyStore.List(flags.Limit)
	if err != nil {
		if errors.Is(err, history.ErrNoHistory) {
			printRestoreHistory(a.out, nil)
			return nil
		}
		return err
	}
	printRestoreHistory(a.out, entries)
	return nil
}

func (a *App) restoreEntry(ctx context.Context, entry history.Entry) error {
	if a.client == nil {
		return ErrGitHubClientRequired
	}
	printRestoreStart(a.out, entry.ID, len(entry.Repositories), entry.CreatedAt)
	restored := 0
	for _, repository := range entry.Repositories {
		if err := a.client.StarRepository(ctx, repository.FullName); err != nil {
			printRestoreFailure(a.out, repository.FullName)
			printRestorePartialFailure(a.out, restored, len(entry.Repositories), entry.ID)
			return fmt.Errorf("restore %s: %w", repository.FullName, err)
		}
		restored++
		printRestoreRepository(a.out, repository.FullName)
	}
	printRestoreApplied(a.out, restored)
	return nil
}

func restoreConfirmationRequiredError() error {
	return commandError([]string{
		"› Confirmation",
		"  ◉ Restore changes GitHub stars",
		"  ☞ Rerun with --yes to confirm",
		"  ✓ No GitHub requests were made",
	})
}

func restoreNoHistoryError() error {
	return commandError([]string{
		"› Restore",
		"  ✓ No cleanup history found",
		"  ✓ No GitHub requests were made",
		"  ☞ Start safely with unstar clean --interactive",
	})
}

func restoreEntryNotFoundError(id string) error {
	return commandError([]string{
		"› Restore history",
		"  ◉ Cleanup history entry not found: " + strings.TrimSpace(id),
		"  ✓ No GitHub requests were made",
		"  ☞ List available runs with unstar restore history",
	})
}
