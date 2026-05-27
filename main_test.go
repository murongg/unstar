package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/murongg/unstar/internal/auth"
	githubapi "github.com/murongg/unstar/internal/github"
)

func TestTokenFromEnvPrefersGitHubToken(t *testing.T) {
	token := tokenFromEnv(func(key string) string {
		switch key {
		case "GITHUB_TOKEN":
			return "github-token"
		case "GH_TOKEN":
			return "gh-token"
		default:
			return ""
		}
	})

	if token != "github-token" {
		t.Fatalf("expected github-token, got %q", token)
	}
}

func TestTokenFromEnvSourceReturnsEffectiveSource(t *testing.T) {
	name, token := tokenFromEnvSource(func(key string) string {
		switch key {
		case "GITHUB_TOKEN":
			return "github-token"
		case "GH_TOKEN":
			return "gh-token"
		default:
			return ""
		}
	})

	if name != "GITHUB_TOKEN" || token != "github-token" {
		t.Fatalf("expected GITHUB_TOKEN source, got %q %q", name, token)
	}

	name, token = tokenFromEnvSource(func(key string) string {
		if key == "GH_TOKEN" {
			return "gh-token"
		}
		return ""
	})
	if name != "GH_TOKEN" || token != "gh-token" {
		t.Fatalf("expected GH_TOKEN source, got %q %q", name, token)
	}
}

func TestTokenFromEnvFallsBackToGhToken(t *testing.T) {
	token := tokenFromEnv(func(key string) string {
		if key == "GH_TOKEN" {
			return "gh-token"
		}
		return ""
	})

	if token != "gh-token" {
		t.Fatalf("expected gh-token, got %q", token)
	}
}

func TestTokenFromSourcesFallsBackToStore(t *testing.T) {
	store := auth.NewStore(filepath.Join(t.TempDir(), "config"))
	if err := store.Save("stored-token"); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	token, err := tokenFromSources(func(string) string { return "" }, store)
	if err != nil {
		t.Fatalf("tokenFromSources returned error: %v", err)
	}
	if token != "stored-token" {
		t.Fatalf("expected stored-token, got %q", token)
	}
}

func TestTokenRequiredMessagePrefersLogin(t *testing.T) {
	message := tokenRequiredMessage()
	if !strings.Contains(message, "› Auth") {
		t.Fatalf("expected structured auth section, got %q", message)
	}
	if !strings.Contains(message, "GitHub token required") {
		t.Fatalf("expected clear token-required headline, got %q", message)
	}
	if !strings.Contains(message, "unstar auth login") {
		t.Fatalf("expected message to recommend auth login, got %q", message)
	}
	if !strings.Contains(message, "GITHUB_TOKEN/GH_TOKEN") {
		t.Fatalf("expected message to mention env token fallback, got %q", message)
	}
	if !strings.Contains(message, "Starring") || !strings.Contains(message, "read/write") {
		t.Fatalf("expected message to explain token permissions, got %q", message)
	}
	if !strings.Contains(message, "No GitHub requests were made") {
		t.Fatalf("expected message to reassure no remote changes happened, got %q", message)
	}
	if strings.Contains(message, "auth set <token>") {
		t.Fatalf("expected message not to recommend shell-history token entry, got %q", message)
	}
}

func TestRequiresGitHubClientSkipsAuthCommands(t *testing.T) {
	if requiresGitHubClient([]string{"auth", "set", "token"}) {
		t.Fatal("expected auth command to skip GitHub client")
	}
	if !requiresGitHubClient([]string{"clean", "--suggest"}) {
		t.Fatal("expected clean command to require GitHub client")
	}
	if requiresGitHubClient([]string{"clean", "--apply"}) {
		t.Fatal("expected unconfirmed clean apply to skip GitHub client")
	}
	if !requiresGitHubClient([]string{"clean", "--apply", "--yes"}) {
		t.Fatal("expected confirmed clean apply to require GitHub client")
	}
	if requiresGitHubClient([]string{"restore", "last"}) {
		t.Fatal("expected unconfirmed restore last to skip GitHub client")
	}
	if !requiresGitHubClient([]string{"restore", "last", "--yes"}) {
		t.Fatal("expected restore command to require GitHub client")
	}
	if requiresGitHubClient([]string{"restore", "run", "target"}) {
		t.Fatal("expected unconfirmed restore run to skip GitHub client")
	}
	if !requiresGitHubClient([]string{"restore", "run", "target", "--yes"}) {
		t.Fatal("expected restore run command to require GitHub client")
	}
	if requiresGitHubClient([]string{"restore", "history"}) {
		t.Fatal("expected restore history to skip GitHub client")
	}
	if !requiresGitHubClient([]string{"auth", "check"}) {
		t.Fatal("expected auth check to require GitHub client")
	}
}

func TestRequiresGitHubClientSkipsHelp(t *testing.T) {
	for _, args := range [][]string{
		{"--help"},
		{"-h"},
		{"help"},
		{"clean", "--help"},
		{"clean", "-h"},
		{"completion", "zsh"},
		{"unknown"},
	} {
		if requiresGitHubClient(args) {
			t.Fatalf("expected %v to skip GitHub client", args)
		}
	}
}

func TestCanDeferGitHubClientForConfirmedRestore(t *testing.T) {
	if !canDeferGitHubClientUntilAfterLocalChecks([]string{"restore", "last", "--yes"}) {
		t.Fatal("expected confirmed restore last to defer GitHub client until after local history checks")
	}
	if !canDeferGitHubClientUntilAfterLocalChecks([]string{"restore", "run", "target", "--yes"}) {
		t.Fatal("expected confirmed restore run to defer GitHub client until after local history checks")
	}
	if canDeferGitHubClientUntilAfterLocalChecks([]string{"restore", "last"}) {
		t.Fatal("expected unconfirmed restore last not to use deferred GitHub client path")
	}
	if canDeferGitHubClientUntilAfterLocalChecks([]string{"clean", "--apply", "--yes"}) {
		t.Fatal("expected clean apply to keep normal GitHub client path")
	}
}

func TestDefaultDataDirUsesHomeDotUnstar(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	dir, err := defaultDataDir(func(key string) string {
		if key == "HOME" {
			return home
		}
		return ""
	}, func() (string, error) {
		return filepath.Join(t.TempDir(), "fallback"), nil
	})
	if err != nil {
		t.Fatalf("defaultDataDir returned error: %v", err)
	}

	want := filepath.Join(home, ".unstar")
	if dir != want {
		t.Fatalf("expected %q, got %q", want, dir)
	}
}

func TestDefaultDataDirFallsBackToUserHomeDir(t *testing.T) {
	fallback := filepath.Join(t.TempDir(), "fallback-home")
	dir, err := defaultDataDir(func(string) string { return "" }, func() (string, error) {
		return fallback, nil
	})
	if err != nil {
		t.Fatalf("defaultDataDir returned error: %v", err)
	}

	want := filepath.Join(fallback, ".unstar")
	if dir != want {
		t.Fatalf("expected %q, got %q", want, dir)
	}
}

func TestDefaultDataDirReturnsHomeDirError(t *testing.T) {
	_, err := defaultDataDir(func(string) string { return "" }, func() (string, error) {
		return "", os.ErrNotExist
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestProgressMessage(t *testing.T) {
	message := progressMessage(2, 101)
	if message != "fetched page 2, checked 101 starred repositories" {
		t.Fatalf("unexpected progress message: %q", message)
	}
}

func TestProgressReporterStopsOnFinalProgress(t *testing.T) {
	reporter := newProgressReporter(io.Discard)
	reporter.Report(githubapi.Progress{Page: 1, PageCount: 1, TotalCount: 1, Final: true})

	if reporter.started {
		t.Fatal("expected final progress to stop the spinner before interactive prompts")
	}
}
