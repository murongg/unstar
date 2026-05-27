package cmd

import (
	"sort"

	"github.com/murongg/unstar/internal/clean"
)

type candidateGroup struct {
	Title       string
	Description string
	Candidates  []clean.Candidate
}

func groupCandidates(candidates []clean.Candidate) []candidateGroup {
	highConfidence := candidateGroup{
		Title:       "High confidence cleanup",
		Description: "Archived or disabled repositories are usually safe to unstar.",
	}
	needsReview := candidateGroup{
		Title:       "Needs review",
		Description: "Forks and stale repositories may still be useful; review before removing.",
	}

	for _, candidate := range candidates {
		if isHighConfidence(candidate) {
			highConfidence.Candidates = append(highConfidence.Candidates, candidate)
			continue
		}
		needsReview.Candidates = append(needsReview.Candidates, candidate)
	}

	groups := make([]candidateGroup, 0, 2)
	if len(highConfidence.Candidates) > 0 {
		sortCandidates(highConfidence.Candidates)
		groups = append(groups, highConfidence)
	}
	if len(needsReview.Candidates) > 0 {
		sortCandidates(needsReview.Candidates)
		groups = append(groups, needsReview)
	}
	return groups
}

func orderedCandidates(candidates []clean.Candidate) []clean.Candidate {
	groups := groupCandidates(candidates)
	ordered := make([]clean.Candidate, 0, len(candidates))
	for _, group := range groups {
		ordered = append(ordered, group.Candidates...)
	}
	return ordered
}

func limitResultCandidates(result clean.Result, limit int) clean.Result {
	if result.TotalCandidates == 0 {
		result.TotalCandidates = len(result.Candidates)
	}
	if limit <= 0 || limit >= len(result.Candidates) {
		return result
	}

	result.Candidates = append([]clean.Candidate(nil), result.Candidates[:limit]...)
	return result
}

func splitCandidatesByConfidence(candidates []clean.Candidate) ([]clean.Candidate, []clean.Candidate) {
	highConfidence := make([]clean.Candidate, 0, len(candidates))
	needsReview := make([]clean.Candidate, 0)
	for _, candidate := range candidates {
		if isHighConfidence(candidate) {
			highConfidence = append(highConfidence, candidate)
			continue
		}
		needsReview = append(needsReview, candidate)
	}
	return highConfidence, needsReview
}

func sortCandidates(candidates []clean.Candidate) {
	sort.SliceStable(candidates, func(i, j int) bool {
		left := candidates[i]
		right := candidates[j]
		if len(left.Reasons) != len(right.Reasons) {
			return len(left.Reasons) > len(right.Reasons)
		}

		leftPushedAt := left.Repository.PushedAt
		rightPushedAt := right.Repository.PushedAt
		if leftPushedAt.IsZero() != rightPushedAt.IsZero() {
			return !leftPushedAt.IsZero()
		}
		if !leftPushedAt.Equal(rightPushedAt) {
			return leftPushedAt.Before(rightPushedAt)
		}

		return left.Repository.FullName < right.Repository.FullName
	})
}

func isHighConfidence(candidate clean.Candidate) bool {
	for _, reason := range candidate.Reasons {
		if reason == "archived" || reason == "disabled" {
			return true
		}
	}
	return false
}

func confidenceLabel(candidate clean.Candidate) string {
	if isHighConfidence(candidate) {
		return "High confidence"
	}
	return "Needs review"
}
