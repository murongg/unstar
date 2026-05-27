package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/murongg/unstar/internal/auth"
	"github.com/murongg/unstar/internal/clean"
	"github.com/murongg/unstar/internal/history"
	"github.com/spf13/cobra"
)

type remoteClient interface {
	clean.Client
	StarRepository(ctx context.Context, fullName string) error
	CheckStarringAccess(ctx context.Context) error
}

var ErrGitHubClientRequired = errors.New("GitHub client is not configured")

type App struct {
	client        remoteClient
	authStore     *auth.Store
	historyStore  *history.Store
	reviewer      candidateReviewer
	tokenPrompter tokenPrompter
	envTokenName  string
	envToken      string
	out           io.Writer
	now           func() time.Time
}

type Option func(*App)

func New(client remoteClient, options ...Option) *App {
	app := &App{
		client:        client,
		reviewer:      surveyReviewer{},
		tokenPrompter: surveyTokenPrompter{},
		out:           io.Discard,
		now:           func() time.Time { return time.Now().UTC() },
	}

	for _, option := range options {
		option(app)
	}

	return app
}

func WithOutput(out io.Writer) Option {
	return func(app *App) {
		if out != nil {
			app.out = out
		}
	}
}

func WithNow(now time.Time) Option {
	return func(app *App) {
		app.now = func() time.Time { return now }
	}
}

func WithAuthStore(store *auth.Store) Option {
	return func(app *App) {
		app.authStore = store
	}
}

func WithHistoryStore(store *history.Store) Option {
	return func(app *App) {
		app.historyStore = store
	}
}

func WithReviewer(reviewer candidateReviewer) Option {
	return func(app *App) {
		if reviewer != nil {
			app.reviewer = reviewer
		}
	}
}

func WithTokenPrompter(prompter tokenPrompter) Option {
	return func(app *App) {
		if prompter != nil {
			app.tokenPrompter = prompter
		}
	}
}

func WithAuthEnvironmentToken(name string, token string) Option {
	return func(app *App) {
		app.envTokenName = strings.TrimSpace(name)
		app.envToken = strings.TrimSpace(token)
	}
}

func (a *App) Run(ctx context.Context, args []string) error {
	cmd := a.command(ctx)
	cmd.SetArgs(args)
	cmd.SetOut(a.out)
	cmd.SetErr(io.Discard)
	return cmd.Execute()
}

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

type cleanFlags struct {
	Suggest            bool
	Archived           bool
	Disabled           bool
	Forked             bool
	Stale              string
	Language           string
	Topic              string
	Owner              string
	ProtectRecent      string
	Limit              int
	IncludeRecentStars bool
	Interactive        bool
	Apply              bool
	ApplyReview        bool
	Yes                bool
}

type restoreFlags struct {
	Yes   bool
	Limit int
}

func (a *App) cleanCommand(ctx context.Context) *cobra.Command {
	flags := cleanFlags{}
	cmd := &cobra.Command{
		Use:   "clean",
		Short: "Find cleanup candidates from GitHub stars",
		Long:  "Find cleanup candidates from GitHub stars. Dry run by default; the default list stays strict with high-confidence archived/disabled repositories, while stale/fork review requires explicit flags.",
		Example: strings.Join([]string{
			"  unstar clean",
			"  unstar clean --interactive",
			"  unstar clean --topic cli --stale 1y",
			"  unstar clean --limit 20",
			"  unstar clean --protect-recent 60d",
			"  unstar clean --suggest --apply --yes",
			"  unstar clean --stale 2y --apply --yes --apply-review",
		}, "\n"),
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runClean(ctx, flags)
		},
	}

	cmd.Flags().BoolVar(&flags.Suggest, "suggest", false, "include high-confidence cleanup suggestions")
	cmd.Flags().BoolVar(&flags.Archived, "archived", false, "include archived repositories")
	cmd.Flags().BoolVar(&flags.Disabled, "disabled", false, "include disabled repositories")
	cmd.Flags().BoolVar(&flags.Forked, "forked", false, "include fork repositories")
	cmd.Flags().StringVar(&flags.Stale, "stale", "", "include repositories not pushed within this age, for example 2y")
	cmd.Flags().StringVar(&flags.Language, "lang", "", "filter by primary language")
	cmd.Flags().StringVar(&flags.Topic, "topic", "", "filter by GitHub repository topic")
	cmd.Flags().StringVar(&flags.Owner, "owner", "", "filter by repository owner or organization")
	cmd.Flags().StringVar(&flags.ProtectRecent, "protect-recent", "", "protect repositories starred within this age, for example 60d")
	cmd.Flags().IntVar(&flags.Limit, "limit", 0, "show and process only the first N sorted cleanup candidates")
	cmd.Flags().BoolVar(&flags.IncludeRecentStars, "include-recent-stars", false, "also include repositories protected by the recent-star window")
	cmd.Flags().BoolVarP(&flags.Interactive, "interactive", "i", false, "review candidates interactively and choose which repositories to unstar")
	cmd.Flags().BoolVar(&flags.Apply, "apply", false, "batch unstar high-confidence candidates; needs-review candidates require --apply-review")
	cmd.Flags().BoolVar(&flags.ApplyReview, "apply-review", false, "allow batch apply to unstar needs-review candidates such as stale repositories and forks")
	cmd.Flags().BoolVar(&flags.Yes, "yes", false, "confirm destructive remote changes")

	return cmd
}

func (a *App) runClean(ctx context.Context, flags cleanFlags) error {
	options := clean.Options{
		Suggest:            flags.Suggest,
		Archived:           flags.Archived,
		Disabled:           flags.Disabled,
		Forked:             flags.Forked,
		Language:           flags.Language,
		Topic:              flags.Topic,
		Owner:              flags.Owner,
		IncludeRecentStars: flags.IncludeRecentStars,
		Apply:              flags.Apply,
		Confirmed:          flags.Yes,
	}

	if strings.TrimSpace(flags.Stale) != "" {
		staleAfter, err := parseAge(flags.Stale)
		if err != nil {
			return err
		}
		options.Stale = true
		options.StaleAfter = staleAfter
	}
	if strings.TrimSpace(flags.ProtectRecent) != "" {
		recentStarGrace, err := parseAge(flags.ProtectRecent)
		if err != nil {
			return err
		}
		options.RecentStarGrace = recentStarGrace
	}

	if !options.Suggest && !options.Archived && !options.Disabled && !options.Forked && !options.Stale {
		options.Suggest = true
	}
	if flags.Limit < 0 {
		return fmt.Errorf("limit must be greater than or equal to 0")
	}
	options.Now = a.now()

	if options.Apply && !options.Confirmed && !flags.Interactive {
		return cleanConfirmationRequiredError()
	}

	scanOptions := options
	if flags.Interactive || options.Apply {
		scanOptions.Apply = false
		scanOptions.Confirmed = false
	}

	printCleanupRules(a.out, flags, options)
	printScanStart(a.out)
	result, err := clean.Run(ctx, a.client, scanOptions)
	if err != nil {
		return err
	}

	result.Candidates = orderedCandidates(result.Candidates)
	result = limitResultCandidates(result, flags.Limit)
	printScanResult(a.out, result.Checked)
	printSummary(a.out, result)
	if flags.Interactive {
		return a.runInteractiveClean(ctx, result, options.Now)
	}
	if options.Apply {
		return a.runBatchClean(ctx, result, options.Now, flags.ApplyReview)
	}
	printDryRunResult(a.out, result, options.Now, options)
	return nil
}

func (a *App) runBatchClean(ctx context.Context, result clean.Result, now time.Time, applyReview bool) error {
	fmt.Fprintln(a.out)
	if !printCandidates(a.out, result, now) {
		return nil
	}

	candidates := result.Candidates
	skippedReview := []clean.Candidate(nil)
	if !applyReview {
		candidates, skippedReview = splitCandidatesByConfidence(result.Candidates)
	}

	fmt.Fprintln(a.out)
	printApplyPlan(a.out, candidates, skippedReview, applyReview)
	fmt.Fprintln(a.out)
	printApplyStart(a.out, len(candidates))
	if len(skippedReview) > 0 {
		printApplySkippedReview(a.out, len(skippedReview))
	}
	if len(candidates) == 0 {
		printApplyNoChanges(a.out)
		return nil
	}

	applied, err := a.unstarCandidates(ctx, candidates, func(repository clean.Repository) {
		printApplyRepository(a.out, repository.FullName)
	}, func(repository clean.Repository) {
		printApplyFailure(a.out, repository.FullName)
	})
	if err != nil {
		printApplyPartialFailure(a.out, len(applied), len(candidates))
		if len(applied) > 0 {
			if historyErr := a.saveAndPrintRestoreHistory(applied, candidates, now); historyErr != nil {
				return fmt.Errorf("%w; additionally failed to save restore history: %v", err, historyErr)
			}
		}
		return err
	}

	printApplyApplied(a.out, len(applied))
	if err := a.saveAndPrintRestoreHistory(applied, candidates, now); err != nil {
		return err
	}
	return nil
}

func (a *App) runInteractiveClean(ctx context.Context, result clean.Result, now time.Time) error {
	fmt.Fprintln(a.out)
	if !printCandidates(a.out, result, now) {
		return nil
	}

	fmt.Fprintln(a.out)
	printInteractiveReviewStart(a.out)
	selection, err := a.reviewer.Review(ctx, result.Candidates, now)
	if err != nil {
		return err
	}

	if len(selection.Candidates) == 0 {
		printInteractiveNoSelection(a.out)
		return nil
	}

	printInteractiveSelected(a.out, len(selection.Candidates))
	if !selection.Confirmed {
		printInteractiveCanceled(a.out)
		return nil
	}

	printApplyStart(a.out, len(selection.Candidates))
	applied, err := a.unstarCandidates(ctx, selection.Candidates, func(repository clean.Repository) {
		printApplyRepository(a.out, repository.FullName)
	}, func(repository clean.Repository) {
		printApplyFailure(a.out, repository.FullName)
	})
	if err != nil {
		printApplyPartialFailure(a.out, len(applied), len(selection.Candidates))
		if len(applied) > 0 {
			if historyErr := a.saveAndPrintRestoreHistory(applied, selection.Candidates, now); historyErr != nil {
				return fmt.Errorf("%w; additionally failed to save restore history: %v", err, historyErr)
			}
		}
		return err
	}
	printApplyApplied(a.out, len(applied))
	if err := a.saveAndPrintRestoreHistory(applied, selection.Candidates, now); err != nil {
		return err
	}
	return nil
}

func (a *App) unstarCandidates(ctx context.Context, candidates []clean.Candidate, onApplied func(clean.Repository), onFailed func(clean.Repository)) ([]clean.Repository, error) {
	applied := make([]clean.Repository, 0, len(candidates))
	for _, candidate := range candidates {
		if err := a.client.UnstarRepository(ctx, candidate.Repository.FullName); err != nil {
			if onFailed != nil {
				onFailed(candidate.Repository)
			}
			return applied, fmt.Errorf("unstar %s: %w", candidate.Repository.FullName, err)
		}
		applied = append(applied, candidate.Repository)
		if onApplied != nil {
			onApplied(candidate.Repository)
		}
	}
	return applied, nil
}

func (a *App) saveAndPrintRestoreHistory(repositories []clean.Repository, candidates []clean.Candidate, now time.Time) error {
	path, err := a.saveRestoreHistory(repositories, candidates, now)
	if err != nil {
		return err
	}
	if path != "" {
		printRecoverySaved(a.out, path)
	}
	return nil
}

func (a *App) saveRestoreHistory(repositories []clean.Repository, candidates []clean.Candidate, now time.Time) (string, error) {
	if a.historyStore == nil || len(repositories) == 0 {
		return "", nil
	}

	reasonsByName := make(map[string][]string, len(candidates))
	for _, candidate := range candidates {
		reasonsByName[candidate.Repository.FullName] = candidate.Reasons
	}

	entry := history.Entry{
		ID:        fmt.Sprintf("clean-%d", now.UnixNano()),
		CreatedAt: now,
	}
	for _, repository := range repositories {
		entry.Repositories = append(entry.Repositories, history.Repository{
			FullName: repository.FullName,
			Reasons:  reasonsByName[repository.FullName],
		})
	}

	if err := a.historyStore.Append(entry); err != nil {
		return "", fmt.Errorf("save restore history: %w", err)
	}
	return a.historyStore.Path(), nil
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

func cleanConfirmationRequiredError() error {
	return fmt.Errorf(strings.Join([]string{
		"› Confirmation",
		"  ◉ Refusing to unstar without --yes",
		"  ☞ Review the dry run, then rerun with unstar clean --apply --yes",
		"  ✓ No GitHub requests were made",
	}, "\n"))
}

func restoreConfirmationRequiredError() error {
	return fmt.Errorf(strings.Join([]string{
		"› Confirmation",
		"  ◉ Restore changes GitHub stars",
		"  ☞ Rerun with --yes to confirm",
		"  ✓ No GitHub requests were made",
	}, "\n"))
}

func restoreNoHistoryError() error {
	return fmt.Errorf(strings.Join([]string{
		"› Restore",
		"  ✓ No cleanup history found",
		"  ✓ No GitHub requests were made",
		"  ☞ Start safely with unstar clean --interactive",
	}, "\n"))
}

func restoreEntryNotFoundError(id string) error {
	return fmt.Errorf(strings.Join([]string{
		"› Restore history",
		"  ◉ Cleanup history entry not found: " + strings.TrimSpace(id),
		"  ✓ No GitHub requests were made",
		"  ☞ List available runs with unstar restore history",
	}, "\n"))
}

func parseAge(value string) (time.Duration, error) {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return 0, fmt.Errorf("age is required")
	}

	unit := value[len(value)-1]
	amountText := value[:len(value)-1]
	amount, err := strconv.Atoi(amountText)
	if err != nil || amount <= 0 {
		return 0, fmt.Errorf("invalid age %q", value)
	}

	switch unit {
	case 'd':
		return time.Duration(amount) * 24 * time.Hour, nil
	case 'm':
		return time.Duration(amount) * 30 * 24 * time.Hour, nil
	case 'y':
		return time.Duration(amount) * 365 * 24 * time.Hour, nil
	default:
		return 0, fmt.Errorf("invalid age unit %q in %q", string(unit), value)
	}
}
