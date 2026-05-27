package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/murongg/unstar/internal/clean"
)

const defaultBaseURL = "https://api.github.com"

type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
	progress   func(Progress)
}

type Option func(*Client)

type Progress struct {
	Page       int
	PageCount  int
	TotalCount int
	Final      bool
}

func NewClient(token string, options ...Option) *Client {
	client := &Client{
		baseURL:    defaultBaseURL,
		token:      token,
		httpClient: http.DefaultClient,
	}

	for _, option := range options {
		option(client)
	}

	return client
}

func WithBaseURL(baseURL string) Option {
	return func(client *Client) {
		client.baseURL = strings.TrimRight(baseURL, "/")
	}
}

func WithProgress(progress func(Progress)) Option {
	return func(client *Client) {
		client.progress = progress
	}
}

func (c *Client) StarredRepositories(ctx context.Context) ([]clean.Repository, error) {
	const perPage = 100

	repositories := make([]clean.Repository, 0)
	for page := 1; ; page++ {
		batch, err := c.starredPage(ctx, page, perPage)
		if err != nil {
			return nil, err
		}

		repositories = append(repositories, batch...)
		c.reportProgress(Progress{
			Page:       page,
			PageCount:  len(batch),
			TotalCount: len(repositories),
			Final:      len(batch) < perPage,
		})
		if len(batch) < perPage {
			break
		}
	}

	return repositories, nil
}

func (c *Client) UnstarRepository(ctx context.Context, fullName string) error {
	if !strings.Contains(fullName, "/") {
		return fmt.Errorf("invalid repository full name %q", fullName)
	}

	req, err := c.newRequest(ctx, http.MethodDelete, "/user/starred/"+fullName)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return requestError("delete starred repository", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return responseError(resp)
	}

	return nil
}

func (c *Client) StarRepository(ctx context.Context, fullName string) error {
	if !strings.Contains(fullName, "/") {
		return fmt.Errorf("invalid repository full name %q", fullName)
	}

	req, err := c.newRequest(ctx, http.MethodPut, "/user/starred/"+fullName)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return requestError("put starred repository", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return responseError(resp)
	}

	return nil
}

func (c *Client) CheckStarringAccess(ctx context.Context) error {
	req, err := c.newRequest(ctx, http.MethodGet, "/user/starred?per_page=1")
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github.star+json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return requestError("check GitHub starring access", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return responseError(resp)
	}
	return nil
}

func (c *Client) reportProgress(progress Progress) {
	if c.progress != nil {
		c.progress(progress)
	}
}

func (c *Client) starredPage(ctx context.Context, page int, perPage int) ([]clean.Repository, error) {
	path := fmt.Sprintf("/user/starred?page=%d&per_page=%d&sort=updated", page, perPage)
	req, err := c.newRequest(ctx, http.MethodGet, path)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github.star+json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, requestError("fetch starred repositories", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, responseError(resp)
	}

	var envelopes []starredRepository
	if err := json.NewDecoder(resp.Body).Decode(&envelopes); err != nil {
		return nil, fmt.Errorf("decode starred repositories: %w", err)
	}

	repositories := make([]clean.Repository, 0, len(envelopes))
	for _, envelope := range envelopes {
		repositories = append(repositories, envelope.toCleanRepository())
	}

	return repositories, nil
}

func (c *Client) newRequest(ctx context.Context, method string, path string) (*http.Request, error) {
	baseURL, err := url.Parse(c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse GitHub base URL: %w", err)
	}

	endpoint, err := url.Parse(path)
	if err != nil {
		return nil, fmt.Errorf("parse GitHub endpoint: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, method, baseURL.ResolveReference(endpoint).String(), nil)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(c.token) != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	return req, nil
}

func requestError(action string, err error) error {
	return fmt.Errorf(strings.Join([]string{
		"› GitHub",
		"  ◉ Could not reach GitHub while trying to " + action,
		"  • " + err.Error(),
		"  ☞ Check your network or proxy settings, then retry",
	}, "\n"))
}

func responseError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	message := githubErrorMessage(body)
	status := resp.Status
	if strings.TrimSpace(status) == "" {
		status = http.StatusText(resp.StatusCode)
	}

	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return githubGuidanceError("GitHub authentication failed", fallbackMessage(message, status), "Run unstar auth login to save a valid token")
	case resp.StatusCode == http.StatusForbidden && isRateLimited(resp, message):
		return githubGuidanceError("GitHub API rate limit reached", fallbackMessage(message, status), "Wait for the limit to reset, then retry")
	case resp.StatusCode == http.StatusForbidden:
		return githubGuidanceError("GitHub denied the request", fallbackMessage(message, status), "Check that your fine-grained token has Starring read/write permission")
	case len(body) == 0:
		return githubGuidanceError("GitHub API error", status, "Retry later or run unstar auth check to verify access")
	default:
		return githubGuidanceError("GitHub API error: "+status, strings.TrimSpace(string(body)), "Retry later or run unstar auth check to verify access")
	}
}

func githubGuidanceError(title string, detail string, nextStep string) error {
	lines := []string{
		"› GitHub",
		"  ◉ " + title,
	}
	if strings.TrimSpace(detail) != "" {
		lines = append(lines, "  • "+strings.TrimSpace(detail))
	}
	if strings.TrimSpace(nextStep) != "" {
		lines = append(lines, "  ☞ "+strings.TrimSpace(nextStep))
	}
	return fmt.Errorf(strings.Join(lines, "\n"))
}

func githubErrorMessage(body []byte) string {
	var payload struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return strings.TrimSpace(string(body))
	}
	return strings.TrimSpace(payload.Message)
}

func isRateLimited(resp *http.Response, message string) bool {
	if resp.Header.Get("X-RateLimit-Remaining") == "0" {
		return true
	}
	return strings.Contains(strings.ToLower(message), "rate limit")
}

func fallbackMessage(message string, fallback string) string {
	if strings.TrimSpace(message) != "" {
		return message
	}
	return fallback
}

type starredRepository struct {
	StarredAt string           `json:"starred_at"`
	Repo      githubRepository `json:"repo"`
	githubRepository
}

type githubRepository struct {
	FullName        string   `json:"full_name"`
	URL             string   `json:"html_url"`
	Description     string   `json:"description"`
	Language        string   `json:"language"`
	Topics          []string `json:"topics"`
	StargazersCount int      `json:"stargazers_count"`
	Archived        bool     `json:"archived"`
	Disabled        bool     `json:"disabled"`
	Fork            bool     `json:"fork"`
	PushedAt        string   `json:"pushed_at"`
	StarredAt       string   `json:"starred_at"`
}

func (r starredRepository) toCleanRepository() clean.Repository {
	repository := r.Repo
	if repository.FullName == "" {
		repository = r.githubRepository
	}

	starredAt := r.StarredAt
	if starredAt == "" {
		starredAt = repository.StarredAt
	}

	return clean.Repository{
		FullName:        repository.FullName,
		URL:             repository.URL,
		Description:     repository.Description,
		Language:        repository.Language,
		Topics:          repository.Topics,
		StargazersCount: repository.StargazersCount,
		Archived:        repository.Archived,
		Disabled:        repository.Disabled,
		Fork:            repository.Fork,
		PushedAt:        parseTime(repository.PushedAt),
		StarredAt:       parseTime(starredAt),
	}
}

func parseTime(value string) time.Time {
	if strings.TrimSpace(value) == "" {
		return time.Time{}
	}

	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

var _ clean.Client = (*Client)(nil)
