package cmd

import (
	"strings"
	"testing"
	"time"

	"github.com/murongg/unstar/internal/clean"
)

func TestCandidatePromptLabelIncludesConfidence(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)

	highConfidence := candidatePromptLabel(clean.Candidate{
		Repository: clean.Repository{FullName: "owner/archived"},
		Reasons:    []string{"archived"},
	}, now)
	if !strings.Contains(highConfidence, "High confidence") {
		t.Fatalf("expected high confidence label, got %q", highConfidence)
	}

	needsReview := candidatePromptLabel(clean.Candidate{
		Repository: clean.Repository{FullName: "owner/stale"},
		Reasons:    []string{"stale"},
	}, now)
	if !strings.Contains(needsReview, "Needs review") {
		t.Fatalf("expected needs review label, got %q", needsReview)
	}
}

func TestCandidatePromptLabelIncludesDecisionContext(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)

	label := candidatePromptLabel(clean.Candidate{
		Repository: clean.Repository{
			FullName:    "owner/context",
			Description: "Synthetic project for prompt labels",
			Topics:      []string{"cli", "cleanup"},
			StarredAt:   now.AddDate(-2, 0, 0),
		},
		Reasons: []string{"stale"},
	}, now)

	if !strings.Contains(label, "starred 2y ago") {
		t.Fatalf("expected starred age in label, got %q", label)
	}
	if !strings.Contains(label, "Synthetic project for prompt labels") {
		t.Fatalf("expected description in label, got %q", label)
	}
	if !strings.Contains(label, "cli, cleanup") {
		t.Fatalf("expected topics in label, got %q", label)
	}
}

func TestCandidatePromptLabelExplainsReasons(t *testing.T) {
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)

	label := candidatePromptLabel(clean.Candidate{
		Repository: clean.Repository{
			FullName: "owner/fork-stale",
			Fork:     true,
			PushedAt: now.AddDate(-3, 0, 0),
		},
		Reasons: []string{"fork", "stale"},
	}, now)

	if !strings.Contains(label, "why:") {
		t.Fatalf("expected why prefix in label, got %q", label)
	}
	if !strings.Contains(label, "fork: repository is a fork") {
		t.Fatalf("expected fork explanation in label, got %q", label)
	}
	if !strings.Contains(label, "stale: no pushes for 3y") {
		t.Fatalf("expected stale explanation in label, got %q", label)
	}
	if strings.Contains(label, " · fork, stale") {
		t.Fatalf("expected human-readable reason details instead of raw reason list, got %q", label)
	}
}
