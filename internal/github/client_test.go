package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestStarredRepositoriesParsesStarEnvelope(t *testing.T) {
	var sawAuthorization bool
	var sawAccept bool

	client := NewClient("test-token", WithBaseURL("https://api.example.test"))
	client.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/user/starred" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("page") != "1" {
			t.Fatalf("unexpected page: %s", r.URL.Query().Get("page"))
		}
		if r.Header.Get("Authorization") == "Bearer test-token" {
			sawAuthorization = true
		}
		if r.Header.Get("Accept") == "application/vnd.github.star+json" {
			sawAccept = true
		}

		return jsonResponse(http.StatusOK, `[
			{
				"starred_at": "2023-01-02T03:04:05Z",
				"repo": {
					"full_name": "owner/mock-project",
					"html_url": "https://github.com/owner/mock-project",
					"description": "Synthetic test repository",
					"language": "Go",
					"topics": ["cli", "test"],
					"stargazers_count": 42,
					"archived": true,
					"disabled": false,
					"fork": false,
					"pushed_at": "2022-01-02T03:04:05Z"
				}
			}
		]`), nil
	})}

	repositories, err := client.StarredRepositories(context.Background())
	if err != nil {
		t.Fatalf("StarredRepositories returned error: %v", err)
	}

	if !sawAuthorization {
		t.Fatal("expected Authorization header")
	}
	if !sawAccept {
		t.Fatal("expected star+json Accept header")
	}
	if len(repositories) != 1 {
		t.Fatalf("expected 1 repository, got %d", len(repositories))
	}

	repository := repositories[0]
	if repository.FullName != "owner/mock-project" {
		t.Fatalf("unexpected full name: %s", repository.FullName)
	}
	if repository.URL != "https://github.com/owner/mock-project" {
		t.Fatalf("unexpected repository URL: %s", repository.URL)
	}
	if !repository.Archived {
		t.Fatal("expected archived repository")
	}
	if repository.StarredAt.IsZero() {
		t.Fatal("expected starred_at to be parsed")
	}
	if repository.PushedAt.IsZero() {
		t.Fatal("expected pushed_at to be parsed")
	}
}

func TestStarredRepositoriesReportsPageProgress(t *testing.T) {
	var pages []Progress

	client := NewClient("test-token", WithBaseURL("https://api.example.test"), WithProgress(func(progress Progress) {
		pages = append(pages, progress)
	}))
	client.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Query().Get("page") {
		case "1":
			return jsonResponse(http.StatusOK, starredReposJSON(100)), nil
		case "2":
			return jsonResponse(http.StatusOK, starredReposJSON(1)), nil
		default:
			t.Fatalf("unexpected page: %s", r.URL.Query().Get("page"))
		}
		return nil, nil
	})}
	repositories, err := client.StarredRepositories(context.Background())
	if err != nil {
		t.Fatalf("StarredRepositories returned error: %v", err)
	}

	if len(repositories) != 101 {
		t.Fatalf("expected 101 repositories, got %d", len(repositories))
	}
	if len(pages) != 2 {
		t.Fatalf("expected 2 progress events, got %d", len(pages))
	}
	if pages[0].Page != 1 || pages[0].PageCount != 100 || pages[0].TotalCount != 100 || pages[0].Final {
		t.Fatalf("unexpected first progress event: %+v", pages[0])
	}
	if pages[1].Page != 2 || pages[1].PageCount != 1 || pages[1].TotalCount != 101 || !pages[1].Final {
		t.Fatalf("unexpected second progress event: %+v", pages[1])
	}
}

func TestUnstarRepositoryUsesExpectedEndpoint(t *testing.T) {
	var sawDelete bool

	client := NewClient("test-token", WithBaseURL("https://api.example.test"))
	client.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodDelete && r.URL.Path == "/user/starred/owner/mock-project" {
			sawDelete = true
			return jsonResponse(http.StatusNoContent, ""), nil
		}

		t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		return nil, nil
	})}

	if err := client.UnstarRepository(context.Background(), "owner/mock-project"); err != nil {
		t.Fatalf("UnstarRepository returned error: %v", err)
	}

	if !sawDelete {
		t.Fatal("expected DELETE request")
	}
}

func TestStarRepositoryUsesExpectedEndpoint(t *testing.T) {
	var sawPut bool

	client := NewClient("test-token", WithBaseURL("https://api.example.test"))
	client.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPut && r.URL.Path == "/user/starred/owner/mock-project" {
			sawPut = true
			return jsonResponse(http.StatusNoContent, ""), nil
		}

		t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		return nil, nil
	})}

	if err := client.StarRepository(context.Background(), "owner/mock-project"); err != nil {
		t.Fatalf("StarRepository returned error: %v", err)
	}

	if !sawPut {
		t.Fatal("expected PUT request")
	}
}

func TestCheckStarringAccessUsesOneItemStarredEndpoint(t *testing.T) {
	var sawRequest bool

	client := NewClient("test-token", WithBaseURL("https://api.example.test"))
	client.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet && r.URL.Path == "/user/starred" && r.URL.Query().Get("per_page") == "1" {
			sawRequest = true
			if r.Header.Get("Accept") != "application/vnd.github.star+json" {
				t.Fatalf("expected star+json accept header, got %q", r.Header.Get("Accept"))
			}
			return jsonResponse(http.StatusOK, `[]`), nil
		}

		t.Fatalf("unexpected request: %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		return nil, nil
	})}

	if err := client.CheckStarringAccess(context.Background()); err != nil {
		t.Fatalf("CheckStarringAccess returned error: %v", err)
	}
	if !sawRequest {
		t.Fatal("expected check request")
	}
}

func TestCheckStarringAccessExplainsNetworkFailure(t *testing.T) {
	client := NewClient("test-token", WithBaseURL("https://api.example.test"))
	client.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("synthetic dial failure")
	})}

	err := client.CheckStarringAccess(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	message := err.Error()
	if !strings.Contains(message, "› GitHub") {
		t.Fatalf("expected GitHub error section, got %q", message)
	}
	if !strings.Contains(message, "Could not reach GitHub") {
		t.Fatalf("expected network guidance, got %q", message)
	}
	if !strings.Contains(message, "network or proxy") {
		t.Fatalf("expected proxy guidance, got %q", message)
	}
}

func TestResponseErrorExplainsBadCredentials(t *testing.T) {
	err := responseError(jsonResponse(http.StatusUnauthorized, `{"message":"Bad credentials"}`))
	if err == nil {
		t.Fatal("expected error")
	}

	message := err.Error()
	if !strings.Contains(message, "› GitHub") {
		t.Fatalf("expected GitHub error section, got %q", message)
	}
	if !strings.Contains(message, "GitHub authentication failed") {
		t.Fatalf("expected authentication guidance, got %q", message)
	}
	if !strings.Contains(message, "unstar auth login") {
		t.Fatalf("expected auth login hint, got %q", message)
	}
}

func TestResponseErrorExplainsMissingStarringPermission(t *testing.T) {
	err := responseError(jsonResponse(http.StatusForbidden, `{"message":"Resource not accessible by personal access token"}`))
	if err == nil {
		t.Fatal("expected error")
	}

	message := err.Error()
	if !strings.Contains(message, "› GitHub") {
		t.Fatalf("expected GitHub error section, got %q", message)
	}
	if !strings.Contains(message, "Starring read/write") {
		t.Fatalf("expected starring permission hint, got %q", message)
	}
}

func TestResponseErrorExplainsRateLimit(t *testing.T) {
	response := jsonResponse(http.StatusForbidden, `{"message":"API rate limit exceeded"}`)
	response.Header.Set("X-RateLimit-Remaining", "0")

	err := responseError(response)
	if err == nil {
		t.Fatal("expected error")
	}
	message := err.Error()
	if !strings.Contains(message, "› GitHub") {
		t.Fatalf("expected GitHub error section, got %q", message)
	}
	if !strings.Contains(message, "rate limit") {
		t.Fatalf("expected rate limit hint, got %q", message)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(statusCode int, body string) *http.Response {
	return &http.Response{
		StatusCode: statusCode,
		Status:     http.StatusText(statusCode),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func starredReposJSON(count int) string {
	var builder strings.Builder
	builder.WriteString("[")
	for i := 0; i < count; i++ {
		if i > 0 {
			builder.WriteString(",")
		}
		builder.WriteString(`{
			"starred_at": "2023-01-02T03:04:05Z",
			"repo": {
				"full_name": "owner/mock-project",
				"pushed_at": "2022-01-02T03:04:05Z"
			}
		}`)
	}
	builder.WriteString("]")
	return builder.String()
}
