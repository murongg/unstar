package cli

import (
	"context"

	survey "github.com/AlecAivazis/survey/v2"
)

type tokenPrompter interface {
	PromptToken(ctx context.Context) (string, error)
}

type surveyTokenPrompter struct{}

func (surveyTokenPrompter) PromptToken(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	var token string
	if err := survey.AskOne(&survey.Password{
		Message: "GitHub token",
		Help:    "Use a token with GitHub Starring read/write access.",
	}, &token); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return token, nil
}
