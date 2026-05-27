package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func (a *App) authCommand() *cobra.Command {
	authCommand := &cobra.Command{
		Use:   "auth",
		Short: "Manage GitHub token",
		Long:  "Manage the fine-grained GitHub token used for online star cleanup. Use hidden input with auth login, then verify that Starring read/write permission is available.",
		Example: strings.Join([]string{
			"  unstar auth login",
			"  unstar auth check",
			"  unstar auth status",
			"  unstar auth logout",
		}, "\n"),
	}

	authCommand.AddCommand(&cobra.Command{
		Use:   "login",
		Short: "Save GitHub token using hidden input",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.loginToken(cmd.Context())
		},
	})
	authCommand.AddCommand(&cobra.Command{
		Use:   "set <token>",
		Short: "Save GitHub token from an argument (may be saved in shell history)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.saveToken(args[0])
		},
	})
	authCommand.AddCommand(&cobra.Command{
		Use:   "status",
		Short: "Show GitHub token status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.printAuthStatus()
		},
	})
	authCommand.AddCommand(&cobra.Command{
		Use:   "check",
		Short: "Verify GitHub token and Starring permission",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.checkAuth(cmd.Context())
		},
	})
	authCommand.AddCommand(&cobra.Command{
		Use:     "logout",
		Aliases: []string{"delete", "remove"},
		Short:   "Remove GitHub token",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.deleteToken()
		},
	})

	return authCommand
}

func (a *App) saveToken(token string) error {
	if a.authStore == nil {
		return fmt.Errorf("auth store is not configured")
	}
	if err := a.authStore.Save(token); err != nil {
		return err
	}
	printAuthTokenSaved(a.out, a.authStore.TokenPath())
	return nil
}

func (a *App) loginToken(ctx context.Context) error {
	if a.tokenPrompter == nil {
		return fmt.Errorf("token prompter is not configured")
	}
	token, err := a.tokenPrompter.PromptToken(ctx)
	if err != nil {
		return err
	}
	return a.saveToken(token)
}

func (a *App) printAuthStatus() error {
	if a.authStore == nil {
		return fmt.Errorf("auth store is not configured")
	}
	status, err := a.authStore.Status()
	if err != nil {
		return err
	}
	printAuthStatus(a.out, status, a.envTokenName, a.envToken)
	return nil
}

func (a *App) checkAuth(ctx context.Context) error {
	if a.client == nil {
		return ErrGitHubClientRequired
	}
	if err := a.client.CheckStarringAccess(ctx); err != nil {
		return err
	}
	printAuthCheckOK(a.out)
	return nil
}

func (a *App) deleteToken() error {
	if a.authStore == nil {
		return fmt.Errorf("auth store is not configured")
	}
	if err := a.authStore.Delete(); err != nil {
		return err
	}
	printAuthTokenRemoved(a.out, a.authStore.TokenPath())
	return nil
}
