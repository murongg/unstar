package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/murongg/unstar/internal/auth"
	"github.com/murongg/unstar/internal/clean"
	"github.com/murongg/unstar/internal/history"
)

type fakeClient struct {
	repos          []clean.Repository
	unstarredRepos []string
	starredRepos   []string
	starredCalls   int
	checkCalls     int
	unstarErrAfter int
	starErrAfter   int
}

func (c *fakeClient) StarredRepositories(ctx context.Context) ([]clean.Repository, error) {
	c.starredCalls++
	return c.repos, nil
}

func (c *fakeClient) UnstarRepository(ctx context.Context, fullName string) error {
	if c.unstarErrAfter > 0 && len(c.unstarredRepos) >= c.unstarErrAfter {
		return errors.New("synthetic unstar failure")
	}
	c.unstarredRepos = append(c.unstarredRepos, fullName)
	return nil
}

func (c *fakeClient) StarRepository(ctx context.Context, fullName string) error {
	if c.starErrAfter > 0 && len(c.starredRepos) >= c.starErrAfter {
		return errors.New("synthetic star failure")
	}
	c.starredRepos = append(c.starredRepos, fullName)
	return nil
}

func (c *fakeClient) CheckStarringAccess(ctx context.Context) error {
	c.checkCalls++
	return nil
}

type fakeReviewer struct {
	selection     reviewSelection
	calls         int
	receivedNames []string
	receivedNow   time.Time
}

func (r *fakeReviewer) Review(ctx context.Context, candidates []clean.Candidate, now time.Time) (reviewSelection, error) {
	r.calls++
	r.receivedNow = now
	r.receivedNames = r.receivedNames[:0]
	for _, candidate := range candidates {
		r.receivedNames = append(r.receivedNames, candidate.Repository.FullName)
	}
	return r.selection, nil
}

type fakeTokenPrompter struct {
	token string
	calls int
}

func (p *fakeTokenPrompter) PromptToken(ctx context.Context) (string, error) {
	p.calls++
	return p.token, nil
}

func TestCleanDryRunPrintsCandidates(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName:        "owner/stale",
				URL:             "https://example.test/owner/stale",
				Description:     "Synthetic CLI helper for cleaning GitHub stars",
				Language:        "Go",
				Topics:          []string{"cli", "github"},
				StargazersCount: 42,
				Fork:            true,
				PushedAt:        now.AddDate(-3, 0, 0),
				StarredAt:       now.AddDate(-1, 0, 0),
			},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--suggest", "--forked", "--stale", "2y"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "› Scan") {
		t.Fatalf("expected scan section, got %q", output)
	}
	if !strings.Contains(output, "✓ Checked 1 starred repositories") {
		t.Fatalf("expected checked count, got %q", output)
	}
	if !strings.Contains(output, "DRY RUN") {
		t.Fatalf("expected dry-run output, got %q", output)
	}
	if !strings.Contains(output, "Safer next step") || !strings.Contains(output, "--interactive") {
		t.Fatalf("expected dry-run to recommend interactive review, got %q", output)
	}
	if !strings.Contains(output, "Batch needs-review override") || !strings.Contains(output, "--apply-review") {
		t.Fatalf("expected dry-run to explain needs-review override, got %q", output)
	}
	if !strings.Contains(output, "› Cleanup candidates") {
		t.Fatalf("expected candidates section, got %q", output)
	}
	if !strings.Contains(output, "Found 1 cleanup candidate") {
		t.Fatalf("expected candidate count, got %q", output)
	}
	if !strings.Contains(output, "◉ #1 owner/stale") {
		t.Fatalf("expected numbered needs-review candidate output, got %q", output)
	}
	if !strings.Contains(output, "↳ fork: repository is a fork") {
		t.Fatalf("expected fork reason output, got %q", output)
	}
	if !strings.Contains(output, "↳ stale: no pushes for 3y") {
		t.Fatalf("expected stale reason output, got %q", output)
	}
	for _, noisyField := range []string{"★ 42", "starred 1y ago", "Synthetic CLI helper", "open: https://example.test", "topics: cli, github"} {
		if strings.Contains(output, noisyField) {
			t.Fatalf("expected compact candidate list to hide %q, got %q", noisyField, output)
		}
	}
	if len(client.unstarredRepos) != 0 {
		t.Fatalf("expected dry-run to skip unstar, got %v", client.unstarredRepos)
	}
}

func TestCleanHelpExplainsSafeWorkflow(t *testing.T) {
	var out bytes.Buffer

	app := New(nil, WithOutput(&out))
	err := app.Run(context.Background(), []string{"clean", "--help"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "Dry run by default") {
		t.Fatalf("expected help to explain dry-run default, got %q", output)
	}
	if !strings.Contains(output, "default list stays strict") || !strings.Contains(output, "stale/fork review requires explicit flags") {
		t.Fatalf("expected help to explain strict default list, got %q", output)
	}
	if !strings.Contains(output, "unstar clean --topic cli --stale 1y") {
		t.Fatalf("expected topic example, got %q", output)
	}
	if !strings.Contains(output, "unstar clean --protect-recent 60d") {
		t.Fatalf("expected protect-recent example, got %q", output)
	}
	if !strings.Contains(output, "unstar clean --stale 2y --apply --yes --apply-review") {
		t.Fatalf("expected apply-review example, got %q", output)
	}
	if !strings.Contains(output, "needs-review candidates require --apply-review") {
		t.Fatalf("expected apply flag help to mention needs-review safety, got %q", output)
	}
}

func TestRootHelpExplainsHappyPath(t *testing.T) {
	var out bytes.Buffer

	app := New(nil, WithOutput(&out))
	err := app.Run(context.Background(), []string{"--help"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "online GitHub stars") {
		t.Fatalf("expected root help to explain online-star management, got %q", output)
	}
	if !strings.Contains(output, "Dry run by default") {
		t.Fatalf("expected root help to mention dry-run default, got %q", output)
	}
	for _, want := range []string{
		"unstar auth login",
		"unstar auth check",
		"unstar clean --interactive",
		"unstar clean --topic cli --stale 1y",
		"unstar restore history",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("expected root help to contain %q, got %q", want, output)
		}
	}
	if strings.Contains(output, "unstar clean --archived --apply --yes") {
		t.Fatalf("expected root help not to lead with batch destructive cleanup, got %q", output)
	}
}

func TestAuthHelpExplainsTokenPermission(t *testing.T) {
	var out bytes.Buffer

	app := New(nil, WithOutput(&out))
	err := app.Run(context.Background(), []string{"auth", "--help"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "fine-grained GitHub token") {
		t.Fatalf("expected auth help to explain token type, got %q", output)
	}
	if !strings.Contains(output, "Starring read/write") {
		t.Fatalf("expected auth help to explain required permission, got %q", output)
	}
	if !strings.Contains(output, "hidden input") {
		t.Fatalf("expected auth help to recommend hidden input, got %q", output)
	}
	if !strings.Contains(output, "unstar auth check") {
		t.Fatalf("expected auth check example, got %q", output)
	}
}

func TestRestoreHelpExplainsSafetyBoundary(t *testing.T) {
	var out bytes.Buffer

	app := New(nil, WithOutput(&out))
	err := app.Run(context.Background(), []string{"restore", "--help"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "restore history does not need a GitHub token") {
		t.Fatalf("expected restore help to explain history is local, got %q", output)
	}
	if !strings.Contains(output, "restore last/run re-stars repositories online") {
		t.Fatalf("expected restore help to explain remote changes, got %q", output)
	}
	if !strings.Contains(output, "requires --yes") {
		t.Fatalf("expected restore help to explain --yes requirement, got %q", output)
	}
	if !strings.Contains(output, "unstar restore history") || !strings.Contains(output, "unstar restore run <id> --yes") {
		t.Fatalf("expected restore examples, got %q", output)
	}
}

func TestCleanDryRunGroupsCandidatesByConfidence(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName: "owner/review",
				Fork:     true,
				PushedAt: now.AddDate(-3, 0, 0),
			},
			{
				FullName: "owner/safe-remove",
				Archived: true,
				PushedAt: now.AddDate(-1, 0, 0),
			},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--suggest", "--forked"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	highIndex := strings.Index(output, "High confidence cleanup")
	reviewIndex := strings.Index(output, "Needs review ·")
	archivedIndex := strings.Index(output, "owner/safe-remove")
	forkIndex := strings.Index(output, "owner/review")
	if highIndex == -1 || reviewIndex == -1 {
		t.Fatalf("expected confidence groups, got %q", output)
	}
	if !strings.Contains(output, "1 high confidence") {
		t.Fatalf("expected high confidence summary count, got %q", output)
	}
	if !strings.Contains(output, "1 needs review") {
		t.Fatalf("expected needs review summary count, got %q", output)
	}
	if !strings.Contains(output, "✓ #1 owner/safe-remove") {
		t.Fatalf("expected high confidence candidate marker, got %q", output)
	}
	if !strings.Contains(output, "◉ #2 owner/review") {
		t.Fatalf("expected needs-review candidate marker, got %q", output)
	}
	if !(highIndex < archivedIndex && archivedIndex < reviewIndex && reviewIndex < forkIndex) {
		t.Fatalf("expected high confidence group before review group, got %q", output)
	}
}

func TestCleanDryRunPrintsSummary(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName: "owner/archived",
				Archived: true,
				PushedAt: now.AddDate(-1, 0, 0),
			},
			{
				FullName: "owner/fork-stale",
				Fork:     true,
				PushedAt: now.AddDate(-3, 0, 0),
			},
			{
				FullName:  "owner/recent-stale",
				PushedAt:  now.AddDate(-4, 0, 0),
				StarredAt: now.AddDate(0, 0, -3),
			},
			{
				FullName: "owner/current",
				PushedAt: now.AddDate(0, -1, 0),
			},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--suggest", "--forked", "--stale", "2y"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "› Summary") {
		t.Fatalf("expected summary section, got %q", output)
	}
	if !strings.Contains(output, "2 cleanup candidates from 4 starred repositories") {
		t.Fatalf("expected candidate summary, got %q", output)
	}
	if !strings.Contains(output, "1 high confidence") || !strings.Contains(output, "1 needs review") {
		t.Fatalf("expected confidence summary, got %q", output)
	}
	if !strings.Contains(output, "reasons: archived 1, fork 1, stale 1") {
		t.Fatalf("expected reason summary, got %q", output)
	}
	if !strings.Contains(output, "Skipped 1 recently starred repository") {
		t.Fatalf("expected recent-star protection summary, got %q", output)
	}
}

func TestCleanDefaultListShowsOnlyWorthCleaningCandidates(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName: "owner/archived",
				Archived: true,
				PushedAt: now.AddDate(0, -1, 0),
			},
			{
				FullName: "owner/stale",
				PushedAt: now.AddDate(-3, 0, 0),
			},
			{
				FullName: "owner/fork",
				Fork:     true,
				PushedAt: now.AddDate(0, -1, 0),
			},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "owner/archived") {
		t.Fatalf("expected archived repository in default cleanup list, got %q", output)
	}
	if strings.Contains(output, "owner/stale") || strings.Contains(output, "owner/fork") {
		t.Fatalf("expected default cleanup list to hide stale/fork review noise, got %q", output)
	}
	if !strings.Contains(output, "1 cleanup candidate from 3 starred repositories") {
		t.Fatalf("expected default list to count only worth-cleaning candidates, got %q", output)
	}
	if !strings.Contains(output, "needs-review rules off: forks, stale") {
		t.Fatalf("expected default rules to explain hidden needs-review checks, got %q", output)
	}
	if !strings.Contains(output, "Broader review") || !strings.Contains(output, "--stale 2y --interactive") || !strings.Contains(output, "--forked --interactive") {
		t.Fatalf("expected broader review hints for hidden stale/fork checks, got %q", output)
	}
}

func TestCleanDryRunBroaderReviewHintsOnlyDisabledRules(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	repo := clean.Repository{
		FullName: "owner/stale",
		PushedAt: now.AddDate(-3, 0, 0),
	}
	var out bytes.Buffer

	app := New(&fakeClient{repos: []clean.Repository{repo}}, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--stale", "2y"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if strings.Contains(output, "--stale 2y --interactive") {
		t.Fatalf("expected broader review not to suggest already-enabled stale rule, got %q", output)
	}
	if !strings.Contains(output, "--forked --interactive") {
		t.Fatalf("expected broader review to suggest disabled fork rule, got %q", output)
	}
}

func TestCleanDryRunOmitsBroaderReviewWhenAllReviewRulesEnabled(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	repo := clean.Repository{
		FullName: "owner/fork-stale",
		Fork:     true,
		PushedAt: now.AddDate(-3, 0, 0),
	}
	var out bytes.Buffer

	app := New(&fakeClient{repos: []clean.Repository{repo}}, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--forked", "--stale", "2y"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if strings.Contains(output, "Broader review") {
		t.Fatalf("expected broader review hint to be hidden when stale and fork rules are enabled, got %q", output)
	}
}

func TestCleanDryRunAvoidsHighConfidenceBatchHintWhenOnlyNeedsReview(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	repo := clean.Repository{
		FullName: "owner/stale",
		PushedAt: now.AddDate(-3, 0, 0),
	}
	var out bytes.Buffer

	app := New(&fakeClient{repos: []clean.Repository{repo}}, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--stale", "2y"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if strings.Contains(output, "Batch apply high-confidence only") {
		t.Fatalf("expected needs-review-only dry run not to suggest high-confidence batch apply, got %q", output)
	}
	if !strings.Contains(output, "Batch needs-review override") || !strings.Contains(output, "--apply --yes --apply-review") {
		t.Fatalf("expected needs-review batch command to include apply, yes, and apply-review, got %q", output)
	}
}

func TestCleanDryRunHidesNeedsReviewOverrideWhenOnlyHighConfidence(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	repo := clean.Repository{
		FullName: "owner/archived",
		Archived: true,
		PushedAt: now.AddDate(0, -1, 0),
	}
	var out bytes.Buffer

	app := New(&fakeClient{repos: []clean.Repository{repo}}, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "Batch apply high-confidence only") || !strings.Contains(output, "--apply --yes") {
		t.Fatalf("expected high-confidence dry run to suggest normal batch apply, got %q", output)
	}
	if strings.Contains(output, "Batch needs-review override") || strings.Contains(output, "--apply-review") {
		t.Fatalf("expected high-confidence-only dry run not to mention needs-review override, got %q", output)
	}
}

func TestCleanDryRunPrintsCleanupRuleProfile(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName: "target-org/cli-helper",
				Language: "Go",
				Topics:   []string{"cli"},
				PushedAt: now.AddDate(-3, 0, 0),
			},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{
		"clean",
		"--suggest",
		"--topic", "cli",
		"--owner", "target-org",
		"--lang", "Go",
		"--protect-recent", "60d",
		"--limit", "20",
	})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "› Cleanup rules") {
		t.Fatalf("expected cleanup rules section, got %q", output)
	}
	for _, want := range []string{
		"suggestions: archived, disabled",
		"protect recent stars: 60d",
		"topic: cli",
		"owner: target-org",
		"language: Go",
		"limit: first 20 candidates",
		"✓ high confidence · ◉ needs review",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("expected cleanup rules to contain %q, got %q", want, output)
		}
	}
}

func TestCleanDryRunCanLimitCandidates(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{FullName: "owner/oldest", PushedAt: now.AddDate(-5, 0, 0)},
			{FullName: "owner/middle", PushedAt: now.AddDate(-4, 0, 0)},
			{FullName: "owner/newest", PushedAt: now.AddDate(-3, 0, 0)},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--stale", "2y", "--limit", "2"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "Showing 2 of 3 cleanup candidates") {
		t.Fatalf("expected limited summary, got %q", output)
	}
	if !strings.Contains(output, "owner/oldest") || !strings.Contains(output, "owner/middle") {
		t.Fatalf("expected first two sorted candidates, got %q", output)
	}
	if strings.Contains(output, "owner/newest") {
		t.Fatalf("expected limited candidate to be hidden, got %q", output)
	}
}

func TestCleanDryRunFiltersByTopic(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName: "owner/cli-helper",
				Topics:   []string{"cli", "github"},
				PushedAt: now.AddDate(-3, 0, 0),
			},
			{
				FullName: "owner/frontend-kit",
				Topics:   []string{"frontend"},
				PushedAt: now.AddDate(-3, 0, 0),
			},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--stale", "2y", "--topic", "cli"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "owner/cli-helper") {
		t.Fatalf("expected matching topic candidate, got %q", output)
	}
	if strings.Contains(output, "owner/frontend-kit") {
		t.Fatalf("expected non-matching topic to be filtered out, got %q", output)
	}
}

func TestCleanDryRunFiltersByOwner(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName: "target-org/cli-helper",
				PushedAt: now.AddDate(-3, 0, 0),
			},
			{
				FullName: "other-org/frontend-kit",
				PushedAt: now.AddDate(-3, 0, 0),
			},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--stale", "2y", "--owner", "target-org"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "target-org/cli-helper") {
		t.Fatalf("expected matching owner candidate, got %q", output)
	}
	if strings.Contains(output, "other-org/frontend-kit") {
		t.Fatalf("expected non-matching owner to be filtered out, got %q", output)
	}
}

func TestCleanDryRunMentionsSkippedRecentStars(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName:  "owner/recent",
				PushedAt:  now.AddDate(-3, 0, 0),
				StarredAt: now.AddDate(0, 0, -7),
			},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--stale", "2y"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "Skipped 1 recently starred repository") {
		t.Fatalf("expected skipped recent-star output, got %q", output)
	}
	if !strings.Contains(output, "--include-recent-stars") {
		t.Fatalf("expected include recent stars hint, got %q", output)
	}
	if strings.Contains(output, "owner/recent") {
		t.Fatalf("expected recent star to be protected from candidate list, got %q", output)
	}
}

func TestCleanCanCustomizeRecentStarProtectionWindow(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName:  "owner/starred-last-month",
				PushedAt:  now.AddDate(-3, 0, 0),
				StarredAt: now.AddDate(0, 0, -45),
			},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--stale", "2y", "--protect-recent", "60d"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "Skipped 1 recently starred repository") {
		t.Fatalf("expected custom recent-star protection to skip candidate, got %q", output)
	}
	if strings.Contains(output, "owner/starred-last-month") {
		t.Fatalf("expected protected recent star to stay out of candidate list, got %q", output)
	}
}

func TestCleanDryRunPrintsEmptyStateGuidance(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName: "owner/current",
				PushedAt: now.AddDate(0, -1, 0),
			},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--suggest"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "Nothing to clean") {
		t.Fatalf("expected empty cleanup state, got %q", output)
	}
	if !strings.Contains(output, "› Next steps") {
		t.Fatalf("expected next steps section, got %q", output)
	}
	if !strings.Contains(output, "No stars changed") {
		t.Fatalf("expected no-change reassurance, got %q", output)
	}
	if !strings.Contains(output, "unstar clean --stale 1y --interactive") {
		t.Fatalf("expected deeper stale review hint, got %q", output)
	}
	if !strings.Contains(output, "unstar clean --forked --interactive") {
		t.Fatalf("expected fork review hint, got %q", output)
	}
	if strings.Contains(output, "--apply --yes") {
		t.Fatalf("expected empty state not to suggest batch apply, got %q", output)
	}
}

func TestCleanCanIncludeRecentStars(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName:  "owner/recent",
				PushedAt:  now.AddDate(-3, 0, 0),
				StarredAt: now.AddDate(0, 0, -7),
			},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--stale", "2y", "--include-recent-stars"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "owner/recent") {
		t.Fatalf("expected recent star to be included, got %q", output)
	}
	if strings.Contains(output, "Skipped") {
		t.Fatalf("expected no skipped recent-star output, got %q", output)
	}
}

func TestCleanInteractiveUnstarsSelectedCandidates(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	repos := []clean.Repository{
		{
			FullName: "owner/keep",
			PushedAt: now.AddDate(-3, 0, 0),
		},
		{
			FullName: "owner/remove",
			Archived: true,
			PushedAt: now.AddDate(-4, 0, 0),
		},
	}
	client := &fakeClient{repos: repos}
	reviewer := &fakeReviewer{
		selection: reviewSelection{
			Candidates: []clean.Candidate{
				{
					Repository: repos[1],
					Reasons:    []string{"archived", "stale"},
				},
			},
			Confirmed: true,
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now), WithReviewer(reviewer))
	err := app.Run(context.Background(), []string{"clean", "--interactive", "--suggest", "--stale", "2y"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if reviewer.calls != 1 {
		t.Fatalf("expected reviewer to be called once, got %d", reviewer.calls)
	}
	if strings.Join(reviewer.receivedNames, ",") != "owner/remove,owner/keep" {
		t.Fatalf("expected reviewer to receive high confidence candidates first, got %v", reviewer.receivedNames)
	}
	if len(client.unstarredRepos) != 1 || client.unstarredRepos[0] != "owner/remove" {
		t.Fatalf("expected only owner/remove to be unstarred, got %v", client.unstarredRepos)
	}
	output := out.String()
	if !strings.Contains(output, "› Interactive review") {
		t.Fatalf("expected interactive section, got %q", output)
	}
	if !strings.Contains(output, "✓ Selected 1 repository") {
		t.Fatalf("expected selected count, got %q", output)
	}
	if !strings.Contains(output, "› Apply") {
		t.Fatalf("expected apply section, got %q", output)
	}
	if !strings.Contains(output, "Unstarred owner/remove") {
		t.Fatalf("expected per-repository apply progress, got %q", output)
	}
	if !strings.Contains(output, "✓ Unstarred 1 repository") {
		t.Fatalf("expected apply summary, got %q", output)
	}
}

func TestCleanInteractiveSavesRestoreHistoryForPartialFailure(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	repos := []clean.Repository{
		{FullName: "owner/one", PushedAt: now.AddDate(-3, 0, 0)},
		{FullName: "owner/two", PushedAt: now.AddDate(-4, 0, 0)},
	}
	client := &fakeClient{repos: repos, unstarErrAfter: 1}
	reviewer := &fakeReviewer{
		selection: reviewSelection{
			Candidates: []clean.Candidate{
				{Repository: repos[0], Reasons: []string{"stale"}},
				{Repository: repos[1], Reasons: []string{"stale"}},
			},
			Confirmed: true,
		},
	}
	store := history.NewStore(t.TempDir())
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now), WithReviewer(reviewer), WithHistoryStore(store))
	err := app.Run(context.Background(), []string{"clean", "--interactive", "--stale", "2y"})
	if err == nil {
		t.Fatal("expected partial interactive unstar failure")
	}

	entry, historyErr := store.Last()
	if historyErr != nil {
		t.Fatalf("expected partial restore history, got error: %v", historyErr)
	}
	if len(entry.Repositories) != 1 || entry.Repositories[0].FullName != "owner/one" {
		t.Fatalf("expected only successfully unstarred repository in history, got %+v", entry.Repositories)
	}
	output := out.String()
	if !strings.Contains(output, "Unstarred owner/one") {
		t.Fatalf("expected successful repository progress before failure, got %q", output)
	}
	if !strings.Contains(output, "Failed owner/two") {
		t.Fatalf("expected failed repository progress, got %q", output)
	}
	if !strings.Contains(output, "Unstarred 1 of 2 repositories before failure") {
		t.Fatalf("expected partial failure summary, got %q", output)
	}
	if !strings.Contains(output, "Recovery saved") {
		t.Fatalf("expected recovery output for partial failure, got %q", output)
	}
}

func TestCleanInteractiveCancelSkipsUnstar(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	repo := clean.Repository{
		FullName: "owner/remove",
		PushedAt: now.AddDate(-3, 0, 0),
	}
	client := &fakeClient{repos: []clean.Repository{repo}}
	reviewer := &fakeReviewer{
		selection: reviewSelection{
			Candidates: []clean.Candidate{
				{
					Repository: repo,
					Reasons:    []string{"stale"},
				},
			},
			Confirmed: false,
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now), WithReviewer(reviewer))
	err := app.Run(context.Background(), []string{"clean", "--interactive", "--stale", "2y"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if len(client.unstarredRepos) != 0 {
		t.Fatalf("expected cancel to skip unstar, got %v", client.unstarredRepos)
	}
	if !strings.Contains(out.String(), "Canceled; no stars changed") {
		t.Fatalf("expected cancel output, got %q", out.String())
	}
}

func TestCleanApplyRequiresYes(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName: "owner/stale",
				PushedAt: now.AddDate(-3, 0, 0),
			},
		},
	}

	app := New(client, WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--suggest", "--apply"})
	if err == nil {
		t.Fatal("expected apply without --yes to fail")
	}
	if !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("expected error to mention --yes, got %v", err)
	}
	if !strings.Contains(err.Error(), "› Confirmation") {
		t.Fatalf("expected structured confirmation error, got %v", err)
	}
	if !strings.Contains(err.Error(), "No GitHub requests were made") {
		t.Fatalf("expected no-request reassurance, got %v", err)
	}
	if client.starredCalls != 0 {
		t.Fatalf("expected unconfirmed apply to skip fetching stars, got %d calls", client.starredCalls)
	}
	if len(client.unstarredRepos) != 0 {
		t.Fatalf("expected unconfirmed apply to skip unstar, got %v", client.unstarredRepos)
	}
}

func TestCleanApplyYesDefaultsToHighConfidenceCandidates(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName: "owner/one",
				Archived: true,
				PushedAt: now.AddDate(0, -1, 0),
			},
			{
				FullName: "owner/two",
				PushedAt: now.AddDate(-4, 0, 0),
			},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--suggest", "--stale", "2y", "--apply", "--yes"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if strings.Join(client.unstarredRepos, ",") != "owner/one" {
		t.Fatalf("expected only high confidence repository to be unstarred, got %v", client.unstarredRepos)
	}
	output := out.String()
	if !strings.Contains(output, "› Apply") {
		t.Fatalf("expected apply section, got %q", output)
	}
	if !strings.Contains(output, "› Apply plan") {
		t.Fatalf("expected apply plan section, got %q", output)
	}
	if !strings.Contains(output, "Will unstar 1 high-confidence repository") {
		t.Fatalf("expected high-confidence apply plan, got %q", output)
	}
	if !strings.Contains(output, "Will skip 1 needs-review repository") {
		t.Fatalf("expected needs-review skip plan, got %q", output)
	}
	if !strings.Contains(output, "Unstarred owner/one") {
		t.Fatalf("expected per-repository apply progress, got %q", output)
	}
	if strings.Contains(output, "Unstarred owner/two") {
		t.Fatalf("expected needs-review repository to be skipped, got %q", output)
	}
	if !strings.Contains(output, "Skipped 1 needs-review repository") {
		t.Fatalf("expected needs-review skip output, got %q", output)
	}
	if !strings.Contains(output, "--interactive") || !strings.Contains(output, "--apply-review") {
		t.Fatalf("expected review guidance for skipped candidates, got %q", output)
	}
	if !strings.Contains(output, "✓ Unstarred 1 repository") {
		t.Fatalf("expected apply summary, got %q", output)
	}
}

func TestCleanApplyReviewUnstarsNeedsReviewCandidates(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName: "owner/one",
				PushedAt: now.AddDate(-3, 0, 0),
			},
			{
				FullName: "owner/two",
				PushedAt: now.AddDate(-4, 0, 0),
			},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--stale", "2y", "--apply", "--yes", "--apply-review"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if strings.Join(client.unstarredRepos, ",") != "owner/two,owner/one" {
		t.Fatalf("expected needs-review repositories to be unstarred, got %v", client.unstarredRepos)
	}
	output := out.String()
	if !strings.Contains(output, "Will unstar 2 repositories including needs-review") {
		t.Fatalf("expected apply-review plan, got %q", output)
	}
	if !strings.Contains(output, "Unstarred owner/one") || !strings.Contains(output, "Unstarred owner/two") {
		t.Fatalf("expected per-repository apply progress, got %q", output)
	}
	if strings.Contains(output, "Skipped") {
		t.Fatalf("expected no needs-review skip with --apply-review, got %q", output)
	}
}

func TestCleanApplyReviewRespectsCandidateLimit(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{FullName: "owner/oldest", PushedAt: now.AddDate(-5, 0, 0)},
			{FullName: "owner/middle", PushedAt: now.AddDate(-4, 0, 0)},
			{FullName: "owner/newest", PushedAt: now.AddDate(-3, 0, 0)},
		},
	}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now))
	err := app.Run(context.Background(), []string{"clean", "--stale", "2y", "--limit", "2", "--apply", "--yes", "--apply-review"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if strings.Join(client.unstarredRepos, ",") != "owner/oldest,owner/middle" {
		t.Fatalf("expected only limited candidates to be unstarred, got %v", client.unstarredRepos)
	}
	output := out.String()
	if !strings.Contains(output, "Showing 2 of 3 cleanup candidates") {
		t.Fatalf("expected limited summary, got %q", output)
	}
	if strings.Contains(output, "Unstarred owner/newest") {
		t.Fatalf("expected limited candidate not to be unstarred, got %q", output)
	}
}

func TestCleanApplyYesSavesRestoreHistory(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{
				FullName: "owner/stale",
				Archived: true,
				PushedAt: now.AddDate(0, -1, 0),
			},
		},
	}
	store := history.NewStore(t.TempDir())
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now), WithHistoryStore(store))
	err := app.Run(context.Background(), []string{"clean", "--suggest", "--apply", "--yes"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	entry, err := store.Last()
	if err != nil {
		t.Fatalf("Last returned error: %v", err)
	}
	if len(entry.Repositories) != 1 || entry.Repositories[0].FullName != "owner/stale" {
		t.Fatalf("unexpected history entry: %+v", entry)
	}
	output := out.String()
	if !strings.Contains(output, "Recovery saved") || !strings.Contains(output, "unstar restore last --yes") {
		t.Fatalf("expected recovery output, got %q", output)
	}
}

func TestSaveRestoreHistoryUsesSubsecondRunIDs(t *testing.T) {
	store := history.NewStore(t.TempDir())
	app := New(nil, WithHistoryStore(store))
	candidates := []clean.Candidate{
		{
			Repository: clean.Repository{FullName: "owner/one"},
			Reasons:    []string{"archived"},
		},
	}
	first := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	second := first.Add(500 * time.Millisecond)

	if _, err := app.saveRestoreHistory([]clean.Repository{{FullName: "owner/one"}}, candidates, first); err != nil {
		t.Fatalf("saveRestoreHistory first returned error: %v", err)
	}
	if _, err := app.saveRestoreHistory([]clean.Repository{{FullName: "owner/one"}}, candidates, second); err != nil {
		t.Fatalf("saveRestoreHistory second returned error: %v", err)
	}

	entries, err := store.List(0)
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 history entries, got %d", len(entries))
	}
	if entries[0].ID == entries[1].ID {
		t.Fatalf("expected distinct history ids for same-second cleanups, got %q", entries[0].ID)
	}
}

func TestCleanApplySavesRestoreHistoryForPartialFailure(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []clean.Repository{
			{FullName: "owner/one", PushedAt: now.AddDate(-3, 0, 0)},
			{FullName: "owner/two", PushedAt: now.AddDate(-3, 0, 0)},
		},
		unstarErrAfter: 1,
	}
	store := history.NewStore(t.TempDir())
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now), WithHistoryStore(store))
	err := app.Run(context.Background(), []string{"clean", "--stale", "2y", "--apply", "--yes", "--apply-review"})
	if err == nil {
		t.Fatal("expected partial unstar failure")
	}

	entry, historyErr := store.Last()
	if historyErr != nil {
		t.Fatalf("expected partial restore history, got error: %v", historyErr)
	}
	if len(entry.Repositories) != 1 || entry.Repositories[0].FullName != "owner/one" {
		t.Fatalf("expected only successfully unstarred repository in history, got %+v", entry.Repositories)
	}
	output := out.String()
	if !strings.Contains(output, "Unstarred owner/one") {
		t.Fatalf("expected successful repository progress before failure, got %q", output)
	}
	if !strings.Contains(output, "Failed owner/two") {
		t.Fatalf("expected failed repository progress, got %q", output)
	}
	if !strings.Contains(output, "Unstarred 1 of 2 repositories before failure") {
		t.Fatalf("expected partial failure summary, got %q", output)
	}
	if !strings.Contains(output, "Recovery saved") {
		t.Fatalf("expected recovery output for partial failure, got %q", output)
	}
}

func TestRestoreLastRestarsRepositories(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	store := history.NewStore(t.TempDir())
	err := store.Append(history.Entry{
		ID:        "run-123",
		CreatedAt: now,
		Repositories: []history.Repository{
			{FullName: "owner/one", Reasons: []string{"stale"}},
			{FullName: "owner/two", Reasons: []string{"archived"}},
		},
	})
	if err != nil {
		t.Fatalf("Append returned error: %v", err)
	}
	client := &fakeClient{}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now), WithHistoryStore(store))
	err = app.Run(context.Background(), []string{"restore", "last", "--yes"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if strings.Join(client.starredRepos, ",") != "owner/one,owner/two" {
		t.Fatalf("expected both repositories to be restored, got %v", client.starredRepos)
	}
	output := out.String()
	if !strings.Contains(output, "Restored owner/one") || !strings.Contains(output, "Restored owner/two") {
		t.Fatalf("expected per-repository restore progress, got %q", output)
	}
	if !strings.Contains(output, "✓ Restored 2 repositories") {
		t.Fatalf("expected restore output, got %q", output)
	}
}

func TestRestoreLastPrintsFailureProgress(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	store := history.NewStore(t.TempDir())
	err := store.Append(history.Entry{
		ID:        "run-123",
		CreatedAt: now,
		Repositories: []history.Repository{
			{FullName: "owner/one"},
			{FullName: "owner/two"},
		},
	})
	if err != nil {
		t.Fatalf("Append returned error: %v", err)
	}
	client := &fakeClient{starErrAfter: 1}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithNow(now), WithHistoryStore(store))
	err = app.Run(context.Background(), []string{"restore", "last", "--yes"})
	if err == nil {
		t.Fatal("expected partial restore failure")
	}

	if strings.Join(client.starredRepos, ",") != "owner/one" {
		t.Fatalf("expected only first repository to be restored, got %v", client.starredRepos)
	}
	output := out.String()
	if !strings.Contains(output, "Restored owner/one") {
		t.Fatalf("expected successful restore progress before failure, got %q", output)
	}
	if !strings.Contains(output, "Failed owner/two") {
		t.Fatalf("expected failed restore progress, got %q", output)
	}
	if !strings.Contains(output, "Restored 1 of 2 repositories before failure") {
		t.Fatalf("expected partial restore summary, got %q", output)
	}
	if !strings.Contains(output, "unstar restore run run-123 --yes") {
		t.Fatalf("expected retry command for the same restore run, got %q", output)
	}
}

func TestRestoreLastRequiresYes(t *testing.T) {
	store := history.NewStore(t.TempDir())
	err := store.Append(history.Entry{
		ID:        "run-123",
		CreatedAt: time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC),
		Repositories: []history.Repository{
			{FullName: "owner/one"},
		},
	})
	if err != nil {
		t.Fatalf("Append returned error: %v", err)
	}
	client := &fakeClient{}

	app := New(client, WithHistoryStore(store))
	err = app.Run(context.Background(), []string{"restore", "last"})
	if err == nil {
		t.Fatal("expected restore without --yes to fail")
	}
	if !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("expected error to mention --yes, got %v", err)
	}
	if !strings.Contains(err.Error(), "› Confirmation") {
		t.Fatalf("expected structured confirmation error, got %v", err)
	}
	if !strings.Contains(err.Error(), "No GitHub requests were made") {
		t.Fatalf("expected no-request reassurance, got %v", err)
	}
	if len(client.starredRepos) != 0 {
		t.Fatalf("expected restore without --yes to skip GitHub calls, got %v", client.starredRepos)
	}
}

func TestRestoreLastNoHistoryExplainsNoRemoteChange(t *testing.T) {
	store := history.NewStore(t.TempDir())
	client := &fakeClient{}

	app := New(client, WithHistoryStore(store))
	err := app.Run(context.Background(), []string{"restore", "last", "--yes"})
	if err == nil {
		t.Fatal("expected restore last without history to fail")
	}

	message := err.Error()
	if !strings.Contains(message, "No cleanup history found") {
		t.Fatalf("expected no-history guidance, got %q", message)
	}
	if !strings.Contains(message, "No GitHub requests were made") {
		t.Fatalf("expected no-request reassurance, got %q", message)
	}
	if !strings.Contains(message, "unstar clean --interactive") {
		t.Fatalf("expected clean hint, got %q", message)
	}
	if len(client.starredRepos) != 0 {
		t.Fatalf("expected no restore calls without history, got %v", client.starredRepos)
	}
}

func TestRestoreRunRestarsSpecificHistoryEntry(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	store := history.NewStore(t.TempDir())
	if err := store.Append(history.Entry{
		ID:        "older",
		CreatedAt: now.Add(-time.Hour),
		Repositories: []history.Repository{
			{FullName: "owner/old"},
		},
	}); err != nil {
		t.Fatalf("Append older returned error: %v", err)
	}
	if err := store.Append(history.Entry{
		ID:        "target",
		CreatedAt: now,
		Repositories: []history.Repository{
			{FullName: "owner/one"},
			{FullName: "owner/two"},
		},
	}); err != nil {
		t.Fatalf("Append target returned error: %v", err)
	}
	client := &fakeClient{}
	var out bytes.Buffer

	app := New(client, WithOutput(&out), WithHistoryStore(store))
	err := app.Run(context.Background(), []string{"restore", "run", "target", "--yes"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if strings.Join(client.starredRepos, ",") != "owner/one,owner/two" {
		t.Fatalf("expected target repositories to be restored, got %v", client.starredRepos)
	}
	if !strings.Contains(out.String(), "target") || !strings.Contains(out.String(), "✓ Restored 2 repositories") {
		t.Fatalf("expected specific restore output, got %q", out.String())
	}
}

func TestRestoreRunMissingHistoryEntryExplainsNoRemoteChange(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	store := history.NewStore(t.TempDir())
	if err := store.Append(history.Entry{
		ID:        "available-run",
		CreatedAt: now,
		Repositories: []history.Repository{
			{FullName: "owner/one"},
		},
	}); err != nil {
		t.Fatalf("Append returned error: %v", err)
	}
	client := &fakeClient{}

	app := New(client, WithHistoryStore(store))
	err := app.Run(context.Background(), []string{"restore", "run", "missing-run", "--yes"})
	if err == nil {
		t.Fatal("expected missing restore run to fail")
	}

	message := err.Error()
	if !strings.Contains(message, "› Restore history") {
		t.Fatalf("expected structured restore history error, got %q", message)
	}
	if !strings.Contains(message, "Cleanup history entry not found: missing-run") {
		t.Fatalf("expected missing run id, got %q", message)
	}
	if !strings.Contains(message, "No GitHub requests were made") {
		t.Fatalf("expected no-request reassurance, got %q", message)
	}
	if !strings.Contains(message, "unstar restore history") {
		t.Fatalf("expected restore history hint, got %q", message)
	}
	if len(client.starredRepos) != 0 {
		t.Fatalf("expected missing restore run to skip GitHub calls, got %v", client.starredRepos)
	}
}

func TestRestoreRunRequiresYes(t *testing.T) {
	store := history.NewStore(t.TempDir())
	if err := store.Append(history.Entry{
		ID:        "target",
		CreatedAt: time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC),
		Repositories: []history.Repository{
			{FullName: "owner/one"},
		},
	}); err != nil {
		t.Fatalf("Append returned error: %v", err)
	}
	client := &fakeClient{}

	app := New(client, WithHistoryStore(store))
	err := app.Run(context.Background(), []string{"restore", "run", "target"})
	if err == nil {
		t.Fatal("expected restore run without --yes to fail")
	}
	if !strings.Contains(err.Error(), "› Confirmation") || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("expected structured confirmation error, got %v", err)
	}
	if len(client.starredRepos) != 0 {
		t.Fatalf("expected restore run without --yes to skip GitHub calls, got %v", client.starredRepos)
	}
}

func TestRestoreHistoryPrintsRecentCleanupRuns(t *testing.T) {
	store := history.NewStore(t.TempDir())
	older := time.Date(2026, 5, 26, 12, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	if err := store.Append(history.Entry{
		ID:        "older",
		CreatedAt: older,
		Repositories: []history.Repository{
			{FullName: "owner/old", Reasons: []string{"stale"}},
		},
	}); err != nil {
		t.Fatalf("Append older returned error: %v", err)
	}
	if err := store.Append(history.Entry{
		ID:        "newer",
		CreatedAt: newer,
		Repositories: []history.Repository{
			{FullName: "owner/new", Reasons: []string{"archived"}},
			{FullName: "owner/another", Reasons: []string{"disabled"}},
		},
	}); err != nil {
		t.Fatalf("Append newer returned error: %v", err)
	}
	var out bytes.Buffer

	app := New(nil, WithOutput(&out), WithHistoryStore(store))
	err := app.Run(context.Background(), []string{"restore", "history", "--limit", "1"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "› Restore history") {
		t.Fatalf("expected restore history section, got %q", output)
	}
	if !strings.Contains(output, "newer") || !strings.Contains(output, "2 repositories") {
		t.Fatalf("expected latest cleanup summary, got %q", output)
	}
	if !strings.Contains(output, "owner/new") || strings.Contains(output, "owner/old") {
		t.Fatalf("expected only latest repositories, got %q", output)
	}
	if !strings.Contains(output, "unstar restore run newer --yes") {
		t.Fatalf("expected exact restore command for cleanup run, got %q", output)
	}
	if !strings.Contains(output, "unstar restore last --yes") {
		t.Fatalf("expected restore hint, got %q", output)
	}
}

func TestRestoreHistoryPrintsEmptyState(t *testing.T) {
	var out bytes.Buffer

	app := New(nil, WithOutput(&out), WithHistoryStore(history.NewStore(t.TempDir())))
	err := app.Run(context.Background(), []string{"restore", "history"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if !strings.Contains(out.String(), "No cleanup history found") {
		t.Fatalf("expected empty history output, got %q", out.String())
	}
	if !strings.Contains(out.String(), "No GitHub changes to restore") {
		t.Fatalf("expected restore reassurance, got %q", out.String())
	}
	if !strings.Contains(out.String(), "unstar clean --interactive") {
		t.Fatalf("expected clean hint, got %q", out.String())
	}
	if strings.Contains(out.String(), "unstar restore last --yes") {
		t.Fatalf("expected empty history not to suggest restore last, got %q", out.String())
	}
}

func TestRestoreHistoryMissingHistoryPrintsEmptyState(t *testing.T) {
	store := history.NewStore(t.TempDir())
	var out bytes.Buffer

	app := New(nil, WithOutput(&out), WithHistoryStore(store))
	err := app.Run(context.Background(), []string{"restore", "history"})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.Contains(out.String(), "No cleanup history found") {
		t.Fatalf("expected empty history output, got %q", out.String())
	}
}

func TestAuthSetStatusAndLogout(t *testing.T) {
	store := auth.NewStore(t.TempDir())
	var out bytes.Buffer

	app := New(nil, WithAuthStore(store), WithOutput(&out))
	if err := app.Run(context.Background(), []string{"auth", "set", "ghp_1234567890abcdef"}); err != nil {
		t.Fatalf("auth set returned error: %v", err)
	}
	saveOutput := out.String()
	if !strings.Contains(saveOutput, "› Auth") {
		t.Fatalf("expected auth section, got %q", saveOutput)
	}
	if !strings.Contains(saveOutput, "GitHub token saved") {
		t.Fatalf("expected save message, got %q", out.String())
	}
	if !strings.Contains(saveOutput, store.TokenPath()) {
		t.Fatalf("expected token path in save output, got %q", saveOutput)
	}
	if !strings.Contains(saveOutput, "unstar auth check") {
		t.Fatalf("expected auth check hint after saving token, got %q", saveOutput)
	}

	out.Reset()
	if err := app.Run(context.Background(), []string{"auth", "status"}); err != nil {
		t.Fatalf("auth status returned error: %v", err)
	}
	statusOutput := out.String()
	if !strings.Contains(statusOutput, "› Auth") {
		t.Fatalf("expected auth section, got %q", statusOutput)
	}
	if !strings.Contains(statusOutput, "Stored token configured") {
		t.Fatalf("expected configured status, got %q", statusOutput)
	}
	if strings.Contains(statusOutput, "ghp_1234567890abcdef") {
		t.Fatalf("status leaked raw token: %q", statusOutput)
	}
	if !strings.Contains(statusOutput, "ghp_...cdef") {
		t.Fatalf("expected masked token, got %q", statusOutput)
	}
	if !strings.Contains(statusOutput, "unstar auth check") {
		t.Fatalf("expected auth check hint in status, got %q", statusOutput)
	}

	out.Reset()
	if err := app.Run(context.Background(), []string{"auth", "logout"}); err != nil {
		t.Fatalf("auth logout returned error: %v", err)
	}
	logoutOutput := out.String()
	if !strings.Contains(logoutOutput, "GitHub token removed") {
		t.Fatalf("expected logout output, got %q", logoutOutput)
	}
	if !strings.Contains(logoutOutput, store.TokenPath()) {
		t.Fatalf("expected token path in logout output, got %q", logoutOutput)
	}

	out.Reset()
	if err := app.Run(context.Background(), []string{"auth", "status"}); err != nil {
		t.Fatalf("auth status returned error: %v", err)
	}
	emptyStatusOutput := out.String()
	if !strings.Contains(emptyStatusOutput, "GitHub token not configured") {
		t.Fatalf("expected not configured status, got %q", emptyStatusOutput)
	}
	if !strings.Contains(emptyStatusOutput, "unstar auth login") {
		t.Fatalf("expected login hint when token is missing, got %q", emptyStatusOutput)
	}
	if !strings.Contains(emptyStatusOutput, "Starring read/write") {
		t.Fatalf("expected permission hint when token is missing, got %q", emptyStatusOutput)
	}
}

func TestAuthStatusShowsEnvironmentTokenOverride(t *testing.T) {
	store := auth.NewStore(t.TempDir())
	if err := store.Save("ghp_stored_token_abcdef"); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}
	var out bytes.Buffer

	app := New(nil,
		WithAuthStore(store),
		WithAuthEnvironmentToken("GITHUB_TOKEN", "github_pat_environment_123456"),
		WithOutput(&out),
	)
	if err := app.Run(context.Background(), []string{"auth", "status"}); err != nil {
		t.Fatalf("auth status returned error: %v", err)
	}

	output := out.String()
	if !strings.Contains(output, "Environment token configured") {
		t.Fatalf("expected env token status, got %q", output)
	}
	if !strings.Contains(output, "source: GITHUB_TOKEN") {
		t.Fatalf("expected env token source, got %q", output)
	}
	if !strings.Contains(output, "GITHUB_TOKEN overrides stored token for this run") {
		t.Fatalf("expected env override explanation, got %q", output)
	}
	if !strings.Contains(output, "Stored token configured") {
		t.Fatalf("expected stored token status to remain visible, got %q", output)
	}
	if strings.Contains(output, "github_pat_environment_123456") {
		t.Fatalf("status leaked raw env token: %q", output)
	}
	if !strings.Contains(output, "gith...3456") {
		t.Fatalf("expected masked env token, got %q", output)
	}
}

func TestAuthLoginPromptsAndSavesToken(t *testing.T) {
	store := auth.NewStore(t.TempDir())
	prompter := &fakeTokenPrompter{token: "ghp_synthetic1234567890"}
	var out bytes.Buffer

	app := New(nil, WithAuthStore(store), WithTokenPrompter(prompter), WithOutput(&out))
	if err := app.Run(context.Background(), []string{"auth", "login"}); err != nil {
		t.Fatalf("auth login returned error: %v", err)
	}

	if prompter.calls != 1 {
		t.Fatalf("expected token prompt once, got %d", prompter.calls)
	}
	token, err := store.Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if token != "ghp_synthetic1234567890" {
		t.Fatalf("unexpected token: %q", token)
	}
	output := out.String()
	if !strings.Contains(output, "GitHub token saved") {
		t.Fatalf("expected save output, got %q", output)
	}
	if !strings.Contains(output, "unstar auth check") {
		t.Fatalf("expected auth check hint, got %q", output)
	}
	if strings.Contains(output, "ghp_synthetic1234567890") {
		t.Fatalf("auth login leaked raw token: %q", output)
	}
}

func TestAuthLoginRejectsEmptyToken(t *testing.T) {
	store := auth.NewStore(t.TempDir())
	prompter := &fakeTokenPrompter{token: " "}

	app := New(nil, WithAuthStore(store), WithTokenPrompter(prompter))
	err := app.Run(context.Background(), []string{"auth", "login"})
	if err == nil {
		t.Fatal("expected auth login with empty token to fail")
	}
}

func TestAuthCheckVerifiesGitHubToken(t *testing.T) {
	client := &fakeClient{}
	var out bytes.Buffer

	app := New(client, WithOutput(&out))
	if err := app.Run(context.Background(), []string{"auth", "check"}); err != nil {
		t.Fatalf("auth check returned error: %v", err)
	}

	if client.checkCalls != 1 {
		t.Fatalf("expected GitHub access check once, got %d", client.checkCalls)
	}
	output := out.String()
	if !strings.Contains(output, "GitHub token works") || !strings.Contains(output, "Starring read/write") {
		t.Fatalf("expected successful auth check output, got %q", output)
	}
}

func TestAuthSetRejectsMissingToken(t *testing.T) {
	app := New(nil, WithAuthStore(auth.NewStore(t.TempDir())))

	err := app.Run(context.Background(), []string{"auth", "set"})
	if err == nil {
		t.Fatal("expected auth set without token to fail")
	}
}
