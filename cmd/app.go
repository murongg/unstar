package cmd

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/murongg/unstar/internal/auth"
	"github.com/murongg/unstar/internal/clean"
	"github.com/murongg/unstar/internal/history"
)

type remoteClient interface {
	clean.Client
	StarRepository(ctx context.Context, fullName string) error
	CheckStarringAccess(ctx context.Context) error
}

var ErrGitHubClientRequired = errors.New("GitHub client is not configured")

type App struct {
	client        remoteClient
	authStore     *auth.Store
	historyStore  *history.Store
	reviewer      candidateReviewer
	tokenPrompter tokenPrompter
	envTokenName  string
	envToken      string
	out           io.Writer
	now           func() time.Time
}

type Option func(*App)

func New(client remoteClient, options ...Option) *App {
	app := &App{
		client:        client,
		reviewer:      surveyReviewer{},
		tokenPrompter: surveyTokenPrompter{},
		out:           io.Discard,
		now:           func() time.Time { return time.Now().UTC() },
	}

	for _, option := range options {
		option(app)
	}

	return app
}

func WithOutput(out io.Writer) Option {
	return func(app *App) {
		if out != nil {
			app.out = out
		}
	}
}

func WithNow(now time.Time) Option {
	return func(app *App) {
		app.now = func() time.Time { return now }
	}
}

func WithAuthStore(store *auth.Store) Option {
	return func(app *App) {
		app.authStore = store
	}
}

func WithHistoryStore(store *history.Store) Option {
	return func(app *App) {
		app.historyStore = store
	}
}

func WithReviewer(reviewer candidateReviewer) Option {
	return func(app *App) {
		if reviewer != nil {
			app.reviewer = reviewer
		}
	}
}

func WithTokenPrompter(prompter tokenPrompter) Option {
	return func(app *App) {
		if prompter != nil {
			app.tokenPrompter = prompter
		}
	}
}

func WithAuthEnvironmentToken(name string, token string) Option {
	return func(app *App) {
		app.envTokenName = strings.TrimSpace(name)
		app.envToken = strings.TrimSpace(token)
	}
}

func (a *App) Run(ctx context.Context, args []string) error {
	cmd := a.command(ctx)
	cmd.SetArgs(args)
	cmd.SetOut(a.out)
	cmd.SetErr(io.Discard)
	return cmd.Execute()
}
