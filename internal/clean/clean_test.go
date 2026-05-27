package clean

import (
	"context"
	"testing"
	"time"
)

type fakeClient struct {
	repos          []Repository
	unstarredRepos []string
}

func (c *fakeClient) StarredRepositories(ctx context.Context) ([]Repository, error) {
	return c.repos, nil
}

func (c *fakeClient) UnstarRepository(ctx context.Context, fullName string) error {
	c.unstarredRepos = append(c.unstarredRepos, fullName)
	return nil
}

func TestPlanSuggestsHighConfidenceRepositoriesOnly(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	repos := []Repository{
		{
			FullName: "owner/active",
			Language: "Go",
			PushedAt: now.AddDate(0, -2, 0),
		},
		{
			FullName: "owner/archived",
			Language: "Go",
			Archived: true,
			PushedAt: now.AddDate(0, -1, 0),
		},
		{
			FullName: "owner/stale",
			Language: "Go",
			PushedAt: now.AddDate(-3, 0, 0),
		},
		{
			FullName: "owner/fork",
			Language: "Go",
			Fork:     true,
			PushedAt: now.AddDate(0, -1, 0),
		},
	}

	result, err := Plan(repos, Options{
		Suggest:    true,
		StaleAfter: 2 * 365 * 24 * time.Hour,
		Now:        now,
	})
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}

	if len(result.Candidates) != 1 {
		t.Fatalf("expected 1 high-confidence candidate, got %d", len(result.Candidates))
	}
	if result.Checked != 4 {
		t.Fatalf("expected 4 checked repositories, got %d", result.Checked)
	}

	assertCandidate(t, result.Candidates[0], "owner/archived", "archived")
}

func TestPlanFiltersByLanguage(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	repos := []Repository{
		{
			FullName: "owner/stale-go",
			Language: "Go",
			PushedAt: now.AddDate(-3, 0, 0),
		},
		{
			FullName: "owner/stale-js",
			Language: "JavaScript",
			PushedAt: now.AddDate(-3, 0, 0),
		},
	}

	result, err := Plan(repos, Options{
		Stale:      true,
		Language:   "go",
		StaleAfter: 2 * 365 * 24 * time.Hour,
		Now:        now,
	})
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}

	if len(result.Candidates) != 1 {
		t.Fatalf("expected 1 candidate, got %d", len(result.Candidates))
	}

	assertCandidate(t, result.Candidates[0], "owner/stale-go", "stale")
}

func TestPlanFiltersByTopic(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	repos := []Repository{
		{
			FullName: "owner/stale-cli",
			Topics:   []string{"CLI", "github"},
			PushedAt: now.AddDate(-3, 0, 0),
		},
		{
			FullName: "owner/stale-ui",
			Topics:   []string{"frontend"},
			PushedAt: now.AddDate(-3, 0, 0),
		},
	}

	result, err := Plan(repos, Options{
		Stale:      true,
		Topic:      "cli",
		StaleAfter: 2 * 365 * 24 * time.Hour,
		Now:        now,
	})
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}

	if len(result.Candidates) != 1 {
		t.Fatalf("expected 1 candidate, got %d", len(result.Candidates))
	}
	assertCandidate(t, result.Candidates[0], "owner/stale-cli", "stale")
}

func TestPlanFiltersByOwner(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	repos := []Repository{
		{
			FullName: "target-org/stale-tool",
			PushedAt: now.AddDate(-3, 0, 0),
		},
		{
			FullName: "other-org/stale-tool",
			PushedAt: now.AddDate(-3, 0, 0),
		},
	}

	result, err := Plan(repos, Options{
		Stale:      true,
		Owner:      "TARGET-ORG",
		StaleAfter: 2 * 365 * 24 * time.Hour,
		Now:        now,
	})
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}

	if len(result.Candidates) != 1 {
		t.Fatalf("expected 1 candidate, got %d", len(result.Candidates))
	}
	assertCandidate(t, result.Candidates[0], "target-org/stale-tool", "stale")
}

func TestPlanArchivedOnlyDoesNotSuggestStaleRepositories(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	repos := []Repository{
		{
			FullName: "owner/archived",
			Archived: true,
			PushedAt: now.AddDate(0, -1, 0),
		},
		{
			FullName: "owner/stale",
			PushedAt: now.AddDate(-3, 0, 0),
		},
	}

	result, err := Plan(repos, Options{
		Archived: true,
		Now:      now,
	})
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}

	if len(result.Candidates) != 1 {
		t.Fatalf("expected 1 candidate, got %d", len(result.Candidates))
	}

	assertCandidate(t, result.Candidates[0], "owner/archived", "archived")
}

func TestPlanSkipsRecentlyStarredCandidatesByDefault(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	repos := []Repository{
		{
			FullName:  "owner/recently-starred",
			PushedAt:  now.AddDate(-3, 0, 0),
			StarredAt: now.AddDate(0, 0, -7),
		},
		{
			FullName:  "owner/old-star",
			PushedAt:  now.AddDate(-3, 0, 0),
			StarredAt: now.AddDate(0, -2, 0),
		},
	}

	result, err := Plan(repos, Options{
		Stale:      true,
		StaleAfter: 2 * 365 * 24 * time.Hour,
		Now:        now,
	})
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}

	if len(result.Candidates) != 1 {
		t.Fatalf("expected 1 candidate, got %d", len(result.Candidates))
	}
	assertCandidate(t, result.Candidates[0], "owner/old-star", "stale")
	if result.SkippedRecentStars != 1 {
		t.Fatalf("expected 1 skipped recent star, got %d", result.SkippedRecentStars)
	}
}

func TestPlanCanIncludeRecentlyStarredCandidates(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	repos := []Repository{
		{
			FullName:  "owner/recently-starred",
			PushedAt:  now.AddDate(-3, 0, 0),
			StarredAt: now.AddDate(0, 0, -7),
		},
	}

	result, err := Plan(repos, Options{
		Stale:              true,
		IncludeRecentStars: true,
		StaleAfter:         2 * 365 * 24 * time.Hour,
		Now:                now,
	})
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}

	if len(result.Candidates) != 1 {
		t.Fatalf("expected 1 candidate, got %d", len(result.Candidates))
	}
	assertCandidate(t, result.Candidates[0], "owner/recently-starred", "stale")
	if result.SkippedRecentStars != 0 {
		t.Fatalf("expected no skipped recent stars, got %d", result.SkippedRecentStars)
	}
}

func TestRunDryRunDoesNotUnstar(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []Repository{
			{
				FullName: "owner/stale",
				PushedAt: now.AddDate(-3, 0, 0),
			},
		},
	}

	result, err := Run(context.Background(), client, Options{
		Stale:      true,
		StaleAfter: 2 * 365 * 24 * time.Hour,
		Now:        now,
	})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if len(result.Candidates) != 1 {
		t.Fatalf("expected 1 candidate, got %d", len(result.Candidates))
	}

	if len(client.unstarredRepos) != 0 {
		t.Fatalf("expected dry-run to skip unstar, got %v", client.unstarredRepos)
	}
}

func TestRunApplyUnstarsCandidatesWhenConfirmed(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []Repository{
			{
				FullName: "owner/stale",
				PushedAt: now.AddDate(-3, 0, 0),
			},
		},
	}

	result, err := Run(context.Background(), client, Options{
		Stale:      true,
		Apply:      true,
		Confirmed:  true,
		StaleAfter: 2 * 365 * 24 * time.Hour,
		Now:        now,
	})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if len(result.Applied) != 1 {
		t.Fatalf("expected 1 applied repo, got %d", len(result.Applied))
	}

	if len(client.unstarredRepos) != 1 || client.unstarredRepos[0] != "owner/stale" {
		t.Fatalf("expected owner/stale to be unstarred, got %v", client.unstarredRepos)
	}
}

func TestRunApplyRequiresConfirmation(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	client := &fakeClient{
		repos: []Repository{
			{
				FullName: "owner/stale",
				PushedAt: now.AddDate(-3, 0, 0),
			},
		},
	}

	_, err := Run(context.Background(), client, Options{
		Stale:      true,
		Apply:      true,
		StaleAfter: 2 * 365 * 24 * time.Hour,
		Now:        now,
	})
	if err == nil {
		t.Fatal("expected apply without confirmation to fail")
	}

	if len(client.unstarredRepos) != 0 {
		t.Fatalf("expected unconfirmed apply to skip unstar, got %v", client.unstarredRepos)
	}
}

func assertCandidate(t *testing.T, candidate Candidate, fullName string, reason string) {
	t.Helper()

	if candidate.Repository.FullName != fullName {
		t.Fatalf("expected candidate %q, got %q", fullName, candidate.Repository.FullName)
	}

	for _, candidateReason := range candidate.Reasons {
		if candidateReason == reason {
			return
		}
	}

	t.Fatalf("expected reason %q in %v", reason, candidate.Reasons)
}
