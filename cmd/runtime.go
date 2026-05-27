package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/briandowns/spinner"
	"github.com/murongg/unstar/internal/auth"
	githubapi "github.com/murongg/unstar/internal/github"
	"github.com/murongg/unstar/internal/history"
)

func Main(args []string, getenv func(string) string, userHomeDir func() (string, error), stdout io.Writer, stderr io.Writer) int {
	dataDir, err := defaultDataDir(getenv, userHomeDir)
	if err != nil {
		fmt.Fprintln(stderr, "resolve data directory:", err)
		return 1
	}
	store := auth.NewStore(dataDir)
	historyStore := history.NewStore(dataDir)
	envTokenName, envToken := tokenFromEnvSource(getenv)

	if canDeferGitHubClientUntilAfterLocalChecks(args) {
		app := New(nil, WithAuthStore(store), WithHistoryStore(historyStore), WithAuthEnvironmentToken(envTokenName, envToken), WithOutput(stdout))
		if err := app.Run(context.Background(), args); err != nil {
			if !errors.Is(err, ErrGitHubClientRequired) {
				fmt.Fprintln(stderr, err)
				return 1
			}
		} else {
			return 0
		}
	}

	if requiresGitHubClient(args) {
		token, err := tokenFromSources(getenv, store)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if token == "" {
			fmt.Fprintln(stderr, tokenRequiredMessage())
			return 1
		}
		reporter := newProgressReporter(stderr)
		defer reporter.Stop()

		client := githubapi.NewClient(token, githubapi.WithProgress(func(progress githubapi.Progress) {
			reporter.Report(progress)
		}))
		app := New(client, WithAuthStore(store), WithHistoryStore(historyStore), WithAuthEnvironmentToken(envTokenName, envToken), WithOutput(stdout))
		if err := app.Run(context.Background(), args); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}

	app := New(nil, WithAuthStore(store), WithHistoryStore(historyStore), WithAuthEnvironmentToken(envTokenName, envToken), WithOutput(stdout))
	if err := app.Run(context.Background(), args); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func tokenFromEnv(getenv func(string) string) string {
	_, token := tokenFromEnvSource(getenv)
	return token
}

func tokenFromEnvSource(getenv func(string) string) (string, string) {
	if token := strings.TrimSpace(getenv("GITHUB_TOKEN")); token != "" {
		return "GITHUB_TOKEN", token
	}
	if token := strings.TrimSpace(getenv("GH_TOKEN")); token != "" {
		return "GH_TOKEN", token
	}
	return "", ""
}

func tokenFromSources(getenv func(string) string, store *auth.Store) (string, error) {
	if token := tokenFromEnv(getenv); token != "" {
		return token, nil
	}
	if store == nil {
		return "", nil
	}
	return store.Load()
}

func tokenRequiredMessage() string {
	return strings.Join([]string{
		"› Auth",
		"  ◉ GitHub token required",
		"  ☞ Save securely with unstar auth login",
		"  ☞ Or set GITHUB_TOKEN/GH_TOKEN for this run",
		"  ☞ Required permission: Starring read/write",
		"  ✓ No GitHub requests were made",
	}, "\n")
}

func requiresGitHubClient(args []string) bool {
	if len(args) == 0 {
		return true
	}
	for _, arg := range args {
		if arg == "--help" || arg == "-h" {
			return false
		}
	}
	if args[0] == "clean" {
		if boolFlagEnabled(args[1:], "apply") && !boolFlagEnabled(args[1:], "yes") {
			return false
		}
		return true
	}
	if len(args) > 1 && args[0] == "auth" && args[1] == "check" {
		return true
	}
	if len(args) > 1 && args[0] == "restore" && (args[1] == "last" || args[1] == "run") {
		return boolFlagEnabled(args[2:], "yes")
	}
	return false
}

func canDeferGitHubClientUntilAfterLocalChecks(args []string) bool {
	if len(args) < 2 || args[0] != "restore" {
		return false
	}
	if args[1] != "last" && args[1] != "run" {
		return false
	}
	return boolFlagEnabled(args[2:], "yes")
}

func boolFlagEnabled(args []string, name string) bool {
	flag := "--" + name
	for _, arg := range args {
		if arg == flag {
			return true
		}
		if strings.HasPrefix(arg, flag+"=") {
			value := strings.TrimSpace(strings.TrimPrefix(arg, flag+"="))
			return value != "" && value != "0" && !strings.EqualFold(value, "false")
		}
	}
	return false
}

func defaultDataDir(getenv func(string) string, userHomeDir func() (string, error)) (string, error) {
	home := strings.TrimSpace(getenv("HOME"))
	if home == "" {
		var err error
		home, err = userHomeDir()
		if err != nil {
			return "", err
		}
	}
	return filepath.Join(home, ".unstar"), nil
}

type progressReporter struct {
	spinner *spinner.Spinner
	started bool
}

func newProgressReporter(out io.Writer) *progressReporter {
	progressSpinner := spinner.New(spinner.CharSets[14], 100*time.Millisecond, spinner.WithWriter(out))
	return &progressReporter{spinner: progressSpinner}
}

func (r *progressReporter) Report(progress githubapi.Progress) {
	if r == nil || r.spinner == nil {
		return
	}
	if !r.started {
		r.spinner.Start()
		r.started = true
	}
	r.spinner.Suffix = " " + progressMessage(progress.Page, progress.TotalCount)
	if progress.Final {
		r.Stop()
	}
}

func (r *progressReporter) Stop() {
	if r == nil || r.spinner == nil || !r.started {
		return
	}
	r.spinner.Stop()
	r.started = false
}

func progressMessage(page int, total int) string {
	return fmt.Sprintf("fetched page %d, checked %d starred repositories", page, total)
}
