package cmd

import (
	"context"
	"strings"

	"github.com/spf13/cobra"
)

func (a *App) command(ctx context.Context) *cobra.Command {
	root := &cobra.Command{
		Use:   "unstar",
		Short: "Clean and manage GitHub stars",
		Long:  "Unstar helps you review online GitHub stars and safely clean up repositories that no longer look useful. Dry run by default; use interactive review for the safest cleanup flow.",
		Example: strings.Join([]string{
			"  unstar auth login",
			"  unstar auth check",
			"  unstar clean --interactive",
			"  unstar clean --topic cli --stale 1y",
			"  unstar restore history",
			"  unstar restore last --yes",
		}, "\n"),
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runClean(ctx, cleanFlags{})
		},
	}

	root.AddCommand(a.cleanCommand(ctx))
	root.AddCommand(a.authCommand())
	root.AddCommand(a.restoreCommand(ctx))

	return root
}

func cleanConfirmationRequiredError() error {
	return commandError([]string{
		"› Confirmation",
		"  ◉ Refusing to unstar without --yes",
		"  ☞ Review the dry run, then rerun with unstar clean --apply --yes",
		"  ✓ No GitHub requests were made",
	})
}
