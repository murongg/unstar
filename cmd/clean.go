package cmd

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/murongg/unstar/internal/clean"
	"github.com/murongg/unstar/internal/history"
	"github.com/spf13/cobra"
)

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
