package cli

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/murongg/unstar/internal/auth"
	"github.com/murongg/unstar/internal/clean"
	"github.com/murongg/unstar/internal/history"
)

type reportStyle struct {
	section func(a ...interface{}) string
	ok      func(a ...interface{}) string
	accent  func(a ...interface{}) string
	muted   func(a ...interface{}) string
	warn    func(a ...interface{}) string
}

func newReportStyle() reportStyle {
	return reportStyle{
		section: color.New(color.FgHiMagenta, color.Bold).SprintFunc(),
		ok:      color.New(color.FgHiGreen).SprintFunc(),
		accent:  color.New(color.FgHiGreen, color.Bold).SprintFunc(),
		muted:   color.New(color.FgHiBlack).SprintFunc(),
		warn:    color.New(color.FgHiYellow).SprintFunc(),
	}
}

func printCleanupRules(out io.Writer, flags cleanFlags, options clean.Options) {
	style := newReportStyle()
	fmt.Fprintln(out, style.section("› Cleanup rules"))
	fmt.Fprintf(out, "  %s mode: %s\n", style.ok("✓"), style.muted(cleanModeLabel(flags)))
	if rules := cleanupRuleLabels(options); len(rules) > 0 {
		fmt.Fprintf(out, "  %s %s: %s\n", style.muted("•"), cleanupRuleHeading(options), style.muted(strings.Join(rules, ", ")))
	}
	if disabledRules := needsReviewRulesOffLabels(options); len(disabledRules) > 0 {
		fmt.Fprintf(out, "  %s needs-review rules off: %s\n", style.muted("•"), style.muted(strings.Join(disabledRules, ", ")))
	}
	fmt.Fprintf(out, "  %s protect recent stars: %s\n", style.muted("•"), style.muted(cleanRecentProtectionLabel(flags, options)))
	for _, filter := range cleanFilterLabels(flags) {
		fmt.Fprintf(out, "  %s %s\n", style.muted("•"), style.muted(filter))
	}
	if flags.Limit > 0 {
		fmt.Fprintf(out, "  %s limit: first %d candidates\n", style.muted("•"), flags.Limit)
	}
	fmt.Fprintf(out, "  %s legend: %s %s %s %s\n", style.muted("•"), style.ok("✓"), style.muted("high confidence"), style.muted("·"), style.warn("◉")+" "+style.muted("needs review"))
	fmt.Fprintln(out)
}

func printScanStart(out io.Writer) {
	style := newReportStyle()
	fmt.Fprintln(out, style.section("› Scan"))
	fmt.Fprintf(out, "  %s %s\n", style.ok("✓"), "Checking GitHub starred repositories")
}

func printScanResult(out io.Writer, checked int) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s Checked %s starred repositories\n", style.ok("✓"), style.accent(checked))
}

func printSummary(out io.Writer, result clean.Result) {
	style := newReportStyle()
	fmt.Fprintln(out)
	fmt.Fprintln(out, style.section("› Summary"))
	fmt.Fprintf(out, "  %s %s from %s\n", style.ok("✓"), style.accent(pluralize(len(result.Candidates), "cleanup candidate", "cleanup candidates")), style.accent(pluralize(result.Checked, "starred repository", "starred repositories")))
	if result.TotalCandidates > len(result.Candidates) {
		fmt.Fprintf(out, "  %s Showing %s of %s\n", style.warn("◉"), style.accent(len(result.Candidates)), style.accent(pluralize(result.TotalCandidates, "cleanup candidate", "cleanup candidates")))
	}

	if len(result.Candidates) > 0 {
		highConfidence, needsReview := confidenceCounts(result.Candidates)
		fmt.Fprintf(out, "  %s %s %s %s\n", style.ok("✓"), style.accent(fmt.Sprintf("%d high confidence", highConfidence)), style.muted("·"), style.accent(fmt.Sprintf("%d needs review", needsReview)))
		if reasons := reasonSummary(result.Candidates); reasons != "" {
			fmt.Fprintf(out, "  %s reasons: %s\n", style.muted("•"), style.muted(reasons))
		}
	}

	printSkippedRecentStars(out, style, result.SkippedRecentStars)
}

func printDryRunResult(out io.Writer, result clean.Result, now time.Time, options clean.Options) {
	style := newReportStyle()

	fmt.Fprintln(out)
	if !printCandidatesWithStyle(out, style, result, now) {
		return
	}

	fmt.Fprintln(out)
	fmt.Fprintln(out, style.section("› Action"))
	fmt.Fprintf(out, "  %s DRY RUN: no stars changed\n", style.warn("◉"))
	fmt.Fprintf(out, "  %s Safer next step: rerun with %s and choose repositories one by one\n", style.muted("☞"), style.accent("--interactive"))
	printBroaderReviewHint(out, style, options)
	printDryRunBatchHints(out, style, result.Candidates)
}

func printBroaderReviewHint(out io.Writer, style reportStyle, options clean.Options) {
	commands := broaderReviewCommands(options)
	if len(commands) == 0 {
		return
	}
	if len(commands) == 1 {
		fmt.Fprintf(out, "  %s Broader review: use %s to include more needs-review candidates\n", style.muted("☞"), style.accent(commands[0]))
		return
	}
	fmt.Fprintf(out, "  %s Broader review: use %s or %s when you want stale/fork candidates too\n", style.muted("☞"), style.accent(commands[0]), style.accent(commands[1]))
}

func broaderReviewCommands(options clean.Options) []string {
	commands := make([]string, 0, 2)
	if !options.Stale {
		commands = append(commands, "--stale "+formatAgeDuration(staleAfterForDisplay(options.StaleAfter))+" --interactive")
	}
	if !options.Forked {
		commands = append(commands, "--forked --interactive")
	}
	return commands
}

func printDryRunBatchHints(out io.Writer, style reportStyle, candidates []clean.Candidate) {
	highConfidence, needsReview := confidenceCounts(candidates)
	if highConfidence > 0 {
		fmt.Fprintf(out, "  %s Batch apply high-confidence only: use %s after reviewing the candidate list\n", style.muted("☞"), style.accent("--apply --yes"))
	}
	if needsReview > 0 {
		fmt.Fprintf(out, "  %s Batch needs-review override: use %s only when you intentionally want stale/fork candidates included\n", style.muted("☞"), style.accent("--apply --yes --apply-review"))
	}
}

func printCandidates(out io.Writer, result clean.Result, now time.Time) bool {
	return printCandidatesWithStyle(out, newReportStyle(), result, now)
}

func printCandidatesWithStyle(out io.Writer, style reportStyle, result clean.Result, now time.Time) bool {
	if len(result.Candidates) == 0 {
		fmt.Fprintln(out, style.section("› Cleanup candidates"))
		fmt.Fprintf(out, "  %s Nothing to clean\n", style.ok("✓"))
		printEmptyCleanupNextSteps(out, style, result)
		return false
	}

	fmt.Fprintln(out, style.section("› Cleanup candidates"))
	fmt.Fprintf(out, "  %s Found %s\n", style.ok("✓"), style.accent(pluralize(len(result.Candidates), "cleanup candidate", "cleanup candidates")))
	groups := groupCandidates(result.Candidates)
	index := 1
	for _, group := range groups {
		fmt.Fprintf(out, "  %s %s %s %s\n", style.section("›"), style.section(group.Title), style.muted("·"), style.muted(group.Description))
		for _, candidate := range group.Candidates {
			printCandidate(out, style, index, candidate, now)
			index++
		}
	}
	return true
}

func printEmptyCleanupNextSteps(out io.Writer, style reportStyle, result clean.Result) {
	fmt.Fprintln(out)
	fmt.Fprintln(out, style.section("› Next steps"))
	fmt.Fprintf(out, "  %s No stars changed\n", style.ok("✓"))
	fmt.Fprintf(out, "  %s Your stars already look safe for the selected cleanup rules\n", style.muted("☞"))
	fmt.Fprintf(out, "  %s Deeper stale review: %s\n", style.muted("☞"), style.accent("unstar clean --stale 1y --interactive"))
	fmt.Fprintf(out, "  %s Review forks only: %s\n", style.muted("☞"), style.accent("unstar clean --forked --interactive"))
	if result.SkippedRecentStars > 0 {
		fmt.Fprintf(out, "  %s Review protected recent stars: %s\n", style.muted("☞"), style.accent("unstar clean --include-recent-stars --interactive"))
	}
}

func printSkippedRecentStars(out io.Writer, style reportStyle, count int) {
	if count == 0 {
		return
	}
	fmt.Fprintf(out, "  %s Skipped %s\n", style.ok("✓"), style.accent(pluralize(count, "recently starred repository", "recently starred repositories")))
	fmt.Fprintf(out, "    %s Use %s to review them anyway\n", style.muted("☞"), style.accent("--include-recent-stars"))
}

func printInteractiveReviewStart(out io.Writer) {
	style := newReportStyle()
	fmt.Fprintln(out, style.section("› Interactive review"))
	fmt.Fprintf(out, "  %s Space to select, enter to continue, then confirm before unstar\n", style.muted("☞"))
}

func printInteractiveNoSelection(out io.Writer) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s No repositories selected; no stars changed\n", style.ok("✓"))
}

func printInteractiveSelected(out io.Writer, count int) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s Selected %s\n", style.ok("✓"), style.accent(pluralize(count, "repository", "repositories")))
}

func printInteractiveCanceled(out io.Writer) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s Canceled; no stars changed\n", style.warn("◉"))
}

func printInteractiveApplied(out io.Writer, count int) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s Unstarred %s\n", style.ok("✓"), style.accent(pluralize(count, "repository", "repositories")))
}

func printApplyStart(out io.Writer, count int) {
	style := newReportStyle()
	fmt.Fprintln(out, style.section("› Apply"))
	if count == 0 {
		fmt.Fprintf(out, "  %s No high-confidence repositories to unstar in batch mode\n", style.warn("◉"))
		return
	}
	fmt.Fprintf(out, "  %s Unstarring %s on GitHub\n", style.ok("✓"), style.accent(pluralize(count, "repository", "repositories")))
}

func printApplyPlan(out io.Writer, candidates []clean.Candidate, skippedReview []clean.Candidate, applyReview bool) {
	style := newReportStyle()
	fmt.Fprintln(out, style.section("› Apply plan"))
	if applyReview {
		fmt.Fprintf(out, "  %s Will unstar %s including needs-review\n", style.warn("◉"), style.accent(pluralize(len(candidates), "repository", "repositories")))
		fmt.Fprintf(out, "  %s This includes stale/fork candidates selected by %s\n", style.muted("☞"), style.accent("--apply-review"))
		return
	}

	fmt.Fprintf(out, "  %s Will unstar %s\n", style.ok("✓"), style.accent(pluralize(len(candidates), "high-confidence repository", "high-confidence repositories")))
	if len(skippedReview) > 0 {
		fmt.Fprintf(out, "  %s Will skip %s\n", style.warn("◉"), style.accent(pluralize(len(skippedReview), "needs-review repository", "needs-review repositories")))
	}
}

func printApplySkippedReview(out io.Writer, count int) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s Skipped %s\n", style.warn("◉"), style.accent(pluralize(count, "needs-review repository", "needs-review repositories")))
	fmt.Fprintf(out, "  %s Safer next step: rerun with %s and choose manually\n", style.muted("☞"), style.accent("--interactive"))
	fmt.Fprintf(out, "  %s Batch override: add %s only after reviewing the candidate list\n", style.muted("☞"), style.accent("--apply-review"))
}

func printApplyNoChanges(out io.Writer) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s No stars changed\n", style.ok("✓"))
}

func printApplyRepository(out io.Writer, fullName string) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s Unstarred %s\n", style.ok("✓"), style.accent(fullName))
}

func printApplyFailure(out io.Writer, fullName string) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s Failed %s\n", style.warn("◉"), style.warn(fullName))
}

func printApplyPartialFailure(out io.Writer, applied int, total int) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s Unstarred %s before failure\n", style.warn("◉"), style.warn(fmt.Sprintf("%d of %d repositories", applied, total)))
}

func printApplyApplied(out io.Writer, count int) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s Unstarred %s\n", style.ok("✓"), style.accent(pluralize(count, "repository", "repositories")))
}

func printRecoverySaved(out io.Writer, path string) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s Recovery saved to %s\n", style.ok("✓"), style.muted(path))
	fmt.Fprintf(out, "  %s Restore with %s\n", style.muted("☞"), style.accent("unstar restore last --yes"))
}

func printAuthCheckOK(out io.Writer) {
	style := newReportStyle()
	fmt.Fprintln(out, style.section("› Auth check"))
	fmt.Fprintf(out, "  %s GitHub token works\n", style.ok("✓"))
	fmt.Fprintf(out, "  %s Starring read/write permission is available\n", style.ok("✓"))
}

func printAuthTokenSaved(out io.Writer, path string) {
	style := newReportStyle()
	fmt.Fprintln(out, style.section("› Auth"))
	fmt.Fprintf(out, "  %s GitHub token saved\n", style.ok("✓"))
	fmt.Fprintf(out, "  %s Token saved to %s\n", style.muted("•"), style.muted(path))
	fmt.Fprintf(out, "  %s Verify access with %s\n", style.muted("☞"), style.accent("unstar auth check"))
}

func printAuthStatus(out io.Writer, status auth.Status, envTokenName string, envToken string) {
	style := newReportStyle()
	fmt.Fprintln(out, style.section("› Auth"))
	envTokenName = strings.TrimSpace(envTokenName)
	envToken = strings.TrimSpace(envToken)
	if envToken != "" {
		fmt.Fprintf(out, "  %s Environment token configured\n", style.ok("✓"))
		if envTokenName != "" {
			fmt.Fprintf(out, "  %s source: %s\n", style.muted("•"), style.muted(envTokenName))
		}
		fmt.Fprintf(out, "  %s token: %s\n", style.muted("•"), style.muted(auth.Mask(envToken)))
		if status.Configured && envTokenName != "" {
			fmt.Fprintf(out, "  %s %s overrides stored token for this run\n", style.warn("◉"), style.accent(envTokenName))
		}
		fmt.Fprintf(out, "  %s Verify access with %s\n", style.muted("☞"), style.accent("unstar auth check"))
		if status.Configured {
			fmt.Fprintf(out, "  %s Stored token configured\n", style.ok("✓"))
			fmt.Fprintf(out, "  %s stored token: %s\n", style.muted("•"), style.muted(status.MaskedToken))
			fmt.Fprintf(out, "  %s path: %s\n", style.muted("•"), style.muted(status.Path))
		} else {
			fmt.Fprintf(out, "  %s No stored token at %s\n", style.muted("•"), style.muted(status.Path))
		}
		return
	}
	if !status.Configured {
		fmt.Fprintf(out, "  %s GitHub token not configured\n", style.warn("◉"))
		fmt.Fprintf(out, "  %s Save securely with %s\n", style.muted("☞"), style.accent("unstar auth login"))
		fmt.Fprintf(out, "  %s Required permission: %s\n", style.muted("☞"), style.accent("Starring read/write"))
		fmt.Fprintf(out, "  %s path: %s\n", style.muted("•"), style.muted(status.Path))
		return
	}

	fmt.Fprintf(out, "  %s Stored token configured\n", style.ok("✓"))
	fmt.Fprintf(out, "  %s token: %s\n", style.muted("•"), style.muted(status.MaskedToken))
	fmt.Fprintf(out, "  %s path: %s\n", style.muted("•"), style.muted(status.Path))
	fmt.Fprintf(out, "  %s Verify access with %s\n", style.muted("☞"), style.accent("unstar auth check"))
}

func printAuthTokenRemoved(out io.Writer, path string) {
	style := newReportStyle()
	fmt.Fprintln(out, style.section("› Auth"))
	fmt.Fprintf(out, "  %s GitHub token removed\n", style.ok("✓"))
	fmt.Fprintf(out, "  %s path: %s\n", style.muted("•"), style.muted(path))
}

func printRestoreStart(out io.Writer, id string, count int, createdAt time.Time) {
	style := newReportStyle()
	fmt.Fprintln(out, style.section("› Restore"))
	if createdAt.IsZero() {
		fmt.Fprintf(out, "  %s Restoring %s from cleanup %s\n", style.ok("✓"), style.accent(pluralize(count, "repository", "repositories")), style.accent(id))
		return
	}
	fmt.Fprintf(out, "  %s Restoring %s from cleanup %s at %s\n", style.ok("✓"), style.accent(pluralize(count, "repository", "repositories")), style.accent(id), style.muted(createdAt.Format(time.RFC3339)))
}

func printRestoreApplied(out io.Writer, count int) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s Restored %s\n", style.ok("✓"), style.accent(pluralize(count, "repository", "repositories")))
}

func printRestoreRepository(out io.Writer, fullName string) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s Restored %s\n", style.ok("✓"), style.accent(fullName))
}

func printRestoreFailure(out io.Writer, fullName string) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s Failed %s\n", style.warn("◉"), style.warn(fullName))
}

func printRestorePartialFailure(out io.Writer, restored int, total int, id string) {
	style := newReportStyle()
	fmt.Fprintf(out, "  %s Restored %s before failure\n", style.warn("◉"), style.warn(fmt.Sprintf("%d of %d repositories", restored, total)))
	fmt.Fprintf(out, "  %s Retry with %s\n", style.muted("☞"), style.accent("unstar restore run "+id+" --yes"))
}

func printRestoreHistory(out io.Writer, entries []history.Entry) {
	style := newReportStyle()
	fmt.Fprintln(out, style.section("› Restore history"))
	if len(entries) == 0 {
		fmt.Fprintf(out, "  %s No cleanup history found\n", style.ok("✓"))
		fmt.Fprintf(out, "  %s No GitHub changes to restore\n", style.ok("✓"))
		fmt.Fprintf(out, "  %s Recovery entries appear here after a successful cleanup\n", style.muted("☞"))
		fmt.Fprintf(out, "  %s Start safely with %s\n", style.muted("☞"), style.accent("unstar clean --interactive"))
		return
	}

	fmt.Fprintf(out, "  %s Found %s\n", style.ok("✓"), style.accent(pluralize(len(entries), "cleanup run", "cleanup runs")))
	for _, entry := range entries {
		fmt.Fprintf(out, "  %s %s %s %s\n", style.ok("✓"), entry.ID, style.muted("·"), style.muted(entry.CreatedAt.Format(time.RFC3339)))
		fmt.Fprintf(out, "    %s %s\n", style.muted("↳"), pluralize(len(entry.Repositories), "repository", "repositories"))
		for _, repository := range entry.Repositories {
			reasons := strings.Join(repository.Reasons, ", ")
			if reasons == "" {
				fmt.Fprintf(out, "    %s %s\n", style.muted("•"), repository.FullName)
				continue
			}
			fmt.Fprintf(out, "    %s %s %s %s\n", style.muted("•"), repository.FullName, style.muted("·"), style.muted(reasons))
		}
		fmt.Fprintf(out, "    %s Restore this run with %s\n", style.muted("☞"), style.accent("unstar restore run "+entry.ID+" --yes"))
	}
	fmt.Fprintf(out, "  %s Restore latest with %s\n", style.muted("☞"), style.accent("unstar restore last --yes"))
}

func printCandidate(out io.Writer, style reportStyle, index int, candidate clean.Candidate, now time.Time) {
	repository := candidate.Repository
	marker := style.warn("◉")
	if isHighConfidence(candidate) {
		marker = style.ok("✓")
	}
	number := style.accent(fmt.Sprintf("#%d", index))
	fmt.Fprintf(out, "  %s %s %s\n", marker, number, repository.FullName)
	for _, reason := range candidate.Reasons {
		fmt.Fprintf(out, "    %s %s\n", style.muted("↳"), reasonDetail(reason, repository, now))
	}
}

func confidenceCounts(candidates []clean.Candidate) (int, int) {
	highConfidence := 0
	needsReview := 0
	for _, candidate := range candidates {
		if isHighConfidence(candidate) {
			highConfidence++
			continue
		}
		needsReview++
	}
	return highConfidence, needsReview
}

func reasonSummary(candidates []clean.Candidate) string {
	counts := make(map[string]int)
	for _, candidate := range candidates {
		for _, reason := range candidate.Reasons {
			counts[reason]++
		}
	}

	order := []string{"archived", "disabled", "fork", "stale"}
	known := make(map[string]bool, len(order))
	parts := make([]string, 0, len(counts))
	for _, reason := range order {
		known[reason] = true
		if count := counts[reason]; count > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", reason, count))
		}
	}

	unknown := make([]string, 0)
	for reason, count := range counts {
		if !known[reason] && count > 0 {
			unknown = append(unknown, fmt.Sprintf("%s %d", reason, count))
		}
	}
	sort.Strings(unknown)
	parts = append(parts, unknown...)
	return strings.Join(parts, ", ")
}

func cleanModeLabel(flags cleanFlags) string {
	switch {
	case flags.Interactive:
		return "interactive review"
	case flags.Apply && flags.ApplyReview:
		return "batch apply including needs-review"
	case flags.Apply:
		return "batch apply high-confidence only"
	default:
		return "dry run, no stars changed"
	}
}

func cleanupRuleHeading(options clean.Options) string {
	if options.Suggest && !options.Forked && !options.Stale {
		return "suggestions"
	}
	return "rules"
}

func cleanupRuleLabels(options clean.Options) []string {
	rules := make([]string, 0, 4)
	if options.Suggest || options.Archived {
		rules = append(rules, "archived")
	}
	if options.Suggest || options.Disabled {
		rules = append(rules, "disabled")
	}
	if options.Forked {
		rules = append(rules, "forks")
	}
	if options.Stale {
		rules = append(rules, "stale > "+formatAgeDuration(staleAfterForDisplay(options.StaleAfter)))
	}
	return rules
}

func needsReviewRulesOffLabels(options clean.Options) []string {
	rules := make([]string, 0, 2)
	if !options.Forked {
		rules = append(rules, "forks")
	}
	if !options.Stale {
		rules = append(rules, "stale")
	}
	return rules
}

func cleanRecentProtectionLabel(flags cleanFlags, options clean.Options) string {
	if flags.IncludeRecentStars {
		return "disabled by --include-recent-stars"
	}
	if value := strings.TrimSpace(flags.ProtectRecent); value != "" {
		return value
	}
	return formatAgeDuration(recentStarGraceForDisplay(options.RecentStarGrace))
}

func cleanFilterLabels(flags cleanFlags) []string {
	filters := make([]string, 0, 4)
	if language := strings.TrimSpace(flags.Language); language != "" {
		filters = append(filters, "language: "+language)
	}
	if topic := strings.TrimSpace(flags.Topic); topic != "" {
		filters = append(filters, "topic: "+topic)
	}
	if owner := strings.TrimSpace(flags.Owner); owner != "" {
		filters = append(filters, "owner: "+owner)
	}
	return filters
}

func staleAfterForDisplay(duration time.Duration) time.Duration {
	if duration != 0 {
		return duration
	}
	return 2 * 365 * 24 * time.Hour
}

func recentStarGraceForDisplay(duration time.Duration) time.Duration {
	if duration != 0 {
		return duration
	}
	return 30 * 24 * time.Hour
}

func formatAgeDuration(duration time.Duration) string {
	if duration <= 0 {
		return "0d"
	}
	days := int(duration.Hours() / 24)
	if days > 0 && days%365 == 0 {
		return fmt.Sprintf("%dy", days/365)
	}
	if days > 0 {
		return fmt.Sprintf("%dd", days)
	}
	return duration.String()
}

func candidateMeta(repository clean.Repository, now time.Time) string {
	parts := make([]string, 0, 4)
	if strings.TrimSpace(repository.Language) != "" {
		parts = append(parts, repository.Language)
	}
	if repository.StargazersCount > 0 {
		parts = append(parts, fmt.Sprintf("★ %d", repository.StargazersCount))
	}
	if !repository.PushedAt.IsZero() {
		parts = append(parts, "updated "+age(repository.PushedAt, now)+" ago")
	}
	if !repository.StarredAt.IsZero() {
		parts = append(parts, "starred "+age(repository.StarredAt, now)+" ago")
	}
	return strings.Join(parts, " · ")
}

func candidateContextDetails(repository clean.Repository) []string {
	details := make([]string, 0, 2)
	if description := strings.TrimSpace(repository.Description); description != "" {
		details = append(details, truncate(description, 120))
	}
	if repositoryURL := strings.TrimSpace(repository.URL); repositoryURL != "" {
		details = append(details, "open: "+repositoryURL)
	}
	if len(repository.Topics) > 0 {
		details = append(details, "topics: "+strings.Join(repository.Topics, ", "))
	}
	return details
}

func age(then time.Time, now time.Time) string {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if then.After(now) {
		return "just now"
	}

	days := int(now.Sub(then).Hours() / 24)
	switch {
	case days >= 365:
		return fmt.Sprintf("%dy", days/365)
	case days >= 30:
		return fmt.Sprintf("%dmo", days/30)
	case days > 0:
		return fmt.Sprintf("%dd", days)
	default:
		return "today"
	}
}

func reasonDetail(reason string, repository clean.Repository, now time.Time) string {
	switch reason {
	case "archived":
		return "archived: repository is archived"
	case "disabled":
		return "disabled: repository is disabled"
	case "fork":
		return "fork: repository is a fork"
	case "stale":
		if repository.PushedAt.IsZero() {
			return "stale: no recent push information"
		}
		return "stale: no pushes for " + age(repository.PushedAt, now)
	default:
		return reason
	}
}

func pluralize(count int, singular string, plural string) string {
	if count == 1 {
		return fmt.Sprintf("1 %s", singular)
	}
	return fmt.Sprintf("%d %s", count, plural)
}

func truncate(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 || len(value) <= limit {
		return value
	}
	if limit <= 1 {
		return value[:limit]
	}
	return strings.TrimSpace(value[:limit-1]) + "…"
}
