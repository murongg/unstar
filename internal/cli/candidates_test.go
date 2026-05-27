package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/murongg/unstar/internal/clean"
)

func TestOrderedCandidatesRanksStrongerSignalsFirst(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)
	candidates := []clean.Candidate{
		{
			Repository: clean.Repository{FullName: "owner/stale-newer", PushedAt: now.AddDate(-2, 0, 0)},
			Reasons:    []string{"stale"},
		},
		{
			Repository: clean.Repository{FullName: "owner/archived", Archived: true, PushedAt: now.AddDate(0, -1, 0)},
			Reasons:    []string{"archived"},
		},
		{
			Repository: clean.Repository{FullName: "owner/fork-stale", Fork: true, PushedAt: now.AddDate(-2, 0, 0)},
			Reasons:    []string{"fork", "stale"},
		},
		{
			Repository: clean.Repository{FullName: "owner/stale-older", PushedAt: now.AddDate(-5, 0, 0)},
			Reasons:    []string{"stale"},
		},
	}

	ordered := orderedCandidates(candidates)
	names := make([]string, 0, len(ordered))
	for _, candidate := range ordered {
		names = append(names, candidate.Repository.FullName)
	}

	want := "owner/archived,owner/fork-stale,owner/stale-older,owner/stale-newer"
	if got := strings.Join(names, ","); got != want {
		t.Fatalf("expected ordered candidates %q, got %q", want, got)
	}
}
