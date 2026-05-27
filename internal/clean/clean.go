package clean

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	defaultStaleAfter      = 2 * 365 * 24 * time.Hour
	defaultRecentStarGrace = 30 * 24 * time.Hour
)

type Client interface {
	StarredRepositories(ctx context.Context) ([]Repository, error)
	UnstarRepository(ctx context.Context, fullName string) error
}

type Repository struct {
	FullName        string
	URL             string
	Description     string
	Language        string
	Topics          []string
	StargazersCount int
	Archived        bool
	Disabled        bool
	Fork            bool
	PushedAt        time.Time
	StarredAt       time.Time
}

type Options struct {
	Suggest            bool
	Archived           bool
	Disabled           bool
	Forked             bool
	Stale              bool
	Language           string
	Topic              string
	Owner              string
	StaleAfter         time.Duration
	RecentStarGrace    time.Duration
	IncludeRecentStars bool
	Apply              bool
	Confirmed          bool
	Now                time.Time
}

type Candidate struct {
	Repository Repository
	Reasons    []string
}

type Result struct {
	Checked            int
	Candidates         []Candidate
	TotalCandidates    int
	Applied            []Repository
	SkippedRecentStars int
}

func Plan(repositories []Repository, options Options) (Result, error) {
	options = normalizeOptions(options)

	candidates := make([]Candidate, 0)
	skippedRecentStars := 0
	for _, repository := range repositories {
		if !matchesLanguage(repository, options.Language) {
			continue
		}
		if !matchesTopic(repository, options.Topic) {
			continue
		}
		if !matchesOwner(repository, options.Owner) {
			continue
		}

		reasons := reasonsFor(repository, options)
		if len(reasons) == 0 {
			continue
		}
		if !options.IncludeRecentStars && isRecentlyStarred(repository, options.Now, options.RecentStarGrace) {
			skippedRecentStars++
			continue
		}

		candidates = append(candidates, Candidate{
			Repository: repository,
			Reasons:    reasons,
		})
	}

	return Result{Checked: len(repositories), Candidates: candidates, TotalCandidates: len(candidates), SkippedRecentStars: skippedRecentStars}, nil
}

func Run(ctx context.Context, client Client, options Options) (Result, error) {
	if client == nil {
		return Result{}, errors.New("clean client is required")
	}

	repositories, err := client.StarredRepositories(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("fetch starred repositories: %w", err)
	}

	result, err := Plan(repositories, options)
	if err != nil {
		return Result{}, err
	}

	if !options.Apply {
		return result, nil
	}

	if !options.Confirmed {
		return Result{}, errors.New("apply requires explicit confirmation")
	}

	for _, candidate := range result.Candidates {
		if err := client.UnstarRepository(ctx, candidate.Repository.FullName); err != nil {
			return result, fmt.Errorf("unstar %s: %w", candidate.Repository.FullName, err)
		}
		result.Applied = append(result.Applied, candidate.Repository)
	}

	return result, nil
}

func normalizeOptions(options Options) Options {
	if options.Now.IsZero() {
		options.Now = time.Now().UTC()
	}
	if options.StaleAfter == 0 {
		options.StaleAfter = defaultStaleAfter
	}
	if options.RecentStarGrace == 0 {
		options.RecentStarGrace = defaultRecentStarGrace
	}
	return options
}

func reasonsFor(repository Repository, options Options) []string {
	reasons := make([]string, 0, 3)

	if (options.Suggest || options.Archived) && repository.Archived {
		reasons = append(reasons, "archived")
	}
	if (options.Suggest || options.Disabled) && repository.Disabled {
		reasons = append(reasons, "disabled")
	}
	if options.Forked && repository.Fork {
		reasons = append(reasons, "fork")
	}
	if options.Stale && isStale(repository, options.Now, options.StaleAfter) {
		reasons = append(reasons, "stale")
	}

	return reasons
}

func isStale(repository Repository, now time.Time, staleAfter time.Duration) bool {
	if repository.PushedAt.IsZero() {
		return false
	}
	return now.Sub(repository.PushedAt) >= staleAfter
}

func isRecentlyStarred(repository Repository, now time.Time, grace time.Duration) bool {
	if repository.StarredAt.IsZero() {
		return false
	}
	return now.Sub(repository.StarredAt) < grace
}

func matchesLanguage(repository Repository, language string) bool {
	if strings.TrimSpace(language) == "" {
		return true
	}
	return strings.EqualFold(repository.Language, strings.TrimSpace(language))
}

func matchesTopic(repository Repository, topic string) bool {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return true
	}
	for _, repositoryTopic := range repository.Topics {
		if strings.EqualFold(strings.TrimSpace(repositoryTopic), topic) {
			return true
		}
	}
	return false
}

func matchesOwner(repository Repository, owner string) bool {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return true
	}

	fullName := strings.TrimSpace(repository.FullName)
	slashIndex := strings.Index(fullName, "/")
	if slashIndex <= 0 {
		return false
	}
	return strings.EqualFold(fullName[:slashIndex], owner)
}
