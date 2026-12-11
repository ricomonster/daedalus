package daedalus

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ricomonster/daedalus/gemini"
	"github.com/ricomonster/daedalus/git"
)

type (
	Changes struct {
		Diff  string
		Files []string
	}
)

type Prompter interface {
	Prompt(ctx context.Context, prompt string) (string, error)
}

type Fallback struct {
	Model  Prompter
	Notify func(reason string)
}

func NewStylusService(gi *git.Client, primary Prompter, fb *Fallback) *StylusService {
	return &StylusService{
		git:            gi,
		primary:        primary,
		fb:             fb,
		primaryTimeout: 45 * time.Second,
	}
}

type StylusService struct {
	git            *git.Client
	primary        Prompter
	fb             *Fallback
	primaryTimeout time.Duration
}

func (c *StylusService) Commit(ctx context.Context, message string) ([]byte, error) {
	return c.git.Commit(message)
}

func (c *StylusService) GetChanges(ctx context.Context) (*Changes, error) {
	// Validate first
	err := c.git.Validate()
	if err != nil {
		return nil, err
	}

	// Get staged diff
	diff, err := c.git.GetStagedDiff()
	if err != nil {
		return nil, err
	}

	files, err := c.git.GetChangedFiles()
	if err != nil {
		return nil, err
	}

	return &Changes{Diff: diff, Files: files}, nil
}

func (c *StylusService) GetCommitMessage(ctx context.Context, changes *Changes, oneline bool) (string, error) {
	prompt := fmt.Sprintf(`Generate a conventional commit message for these changes.
Files: %s 
Diff: %s 
Respond with ONLY the commit message.`,
		strings.Join(changes.Files, " "),
		changes.Diff,
	)

	if oneline {
		prompt += "\nUse exactly one line: conventional commit subject only, no body or markdown."
	}

	if c.fb == nil {
		return c.primary.Prompt(ctx, prompt)
	}

	gemCtx, cancel := context.WithTimeout(ctx, c.primaryTimeout)
	defer cancel()

	text, gemErr := c.primary.Prompt(gemCtx, prompt)
	if gemErr == nil {
		return text, nil
	}
	reason, ok := gemini.Unavailable(gemErr)
	if !ok || ctx.Err() != nil {
		return "", gemErr
	}
	c.fb.Notify(reason)
	text, ocErr := c.fb.Model.Prompt(ctx, prompt)
	if ocErr != nil {
		return "", fmt.Errorf("gemini: %w; opencode fallback: %w", gemErr, ocErr)
	}
	return text, nil
}
