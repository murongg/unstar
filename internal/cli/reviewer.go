package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	survey "github.com/AlecAivazis/survey/v2"
	"github.com/murongg/unstar/internal/clean"
)

type candidateReviewer interface {
	Review(ctx context.Context, candidates []clean.Candidate, now time.Time) (reviewSelection, error)
}

type reviewSelection struct {
	Candidates []clean.Candidate
	Confirmed  bool
}

type surveyReviewer struct{}

func (surveyReviewer) Review(ctx context.Context, candidates []clean.Candidate, now time.Time) (reviewSelection, error) {
	if err := ctx.Err(); err != nil {
		return reviewSelection{}, err
	}

	ordered := orderedCandidates(candidates)
	labels := make([]string, 0, len(ordered))
	byLabel := make(map[string]clean.Candidate, len(candidates))
	for _, candidate := range ordered {
		label := candidatePromptLabel(candidate, now)
		labels = append(labels, label)
		byLabel[label] = candidate
	}

	var selectedLabels []string
	if err := survey.AskOne(&survey.MultiSelect{
		Message:  "Select repositories to unstar",
		Options:  labels,
		PageSize: 12,
	}, &selectedLabels); err != nil {
		return reviewSelection{}, err
	}

	selected := make([]clean.Candidate, 0, len(selectedLabels))
	for _, label := range selectedLabels {
		selected = append(selected, byLabel[label])
	}
	if len(selected) == 0 {
		return reviewSelection{}, ctx.Err()
	}

	var confirmed bool
	if err := survey.AskOne(&survey.Confirm{
		Message: fmt.Sprintf("Unstar %s?", pluralize(len(selected), "selected repository", "selected repositories")),
		Default: false,
	}, &confirmed); err != nil {
		return reviewSelection{}, err
	}

	if err := ctx.Err(); err != nil {
		return reviewSelection{}, err
	}
	return reviewSelection{Candidates: selected, Confirmed: confirmed}, nil
}

func candidatePromptLabel(candidate clean.Candidate, now time.Time) string {
	parts := []string{confidenceLabel(candidate), candidate.Repository.FullName}
	if meta := candidateMeta(candidate.Repository, now); meta != "" {
		parts = append(parts, meta)
	}
	if description := strings.TrimSpace(candidate.Repository.Description); description != "" {
		parts = append(parts, truncate(description, 80))
	}
	if len(candidate.Repository.Topics) > 0 {
		parts = append(parts, "topics: "+strings.Join(candidate.Repository.Topics, ", "))
	}
	if reasons := candidatePromptReasons(candidate, now); reasons != "" {
		parts = append(parts, "why: "+reasons)
	}
	return strings.Join(parts, " · ")
}

func candidatePromptReasons(candidate clean.Candidate, now time.Time) string {
	if len(candidate.Reasons) == 0 {
		return ""
	}

	reasons := make([]string, 0, len(candidate.Reasons))
	for _, reason := range candidate.Reasons {
		reasons = append(reasons, reasonDetail(reason, candidate.Repository, now))
	}
	return strings.Join(reasons, "; ")
}
