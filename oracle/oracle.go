package oracle

import (
	"context"
	"errors"
	"fmt"

	"github.com/ricomonster/daedalus/config"
	"github.com/ricomonster/daedalus/gemini"
	"github.com/ricomonster/daedalus/opencode"
)

// Provider names an LLM backend. SetKey rejects cast values outside these constants.
type Provider string

const (
	Gemini   Provider = "gemini"
	OpenCode Provider = "opencode"
)

// defaultProviderKey is the config key for the provider Prompt tries first.
const defaultProviderKey = "DEFAULT_PROVIDER"

type Client struct {
	config   *config.Config
	gemini   *gemini.Client
	opencode *opencode.Client
}

// New takes an optional URL that overrides the opencode endpoint. Tests use it.
func New(co *config.Config, url ...string) *Client {
	return &Client{
		config:   co,
		gemini:   gemini.New(co),
		opencode: opencode.New(co, url...),
	}
}

func (c *Client) SetKey(ctx context.Context, provider Provider, key string) error {
	switch provider {
	case Gemini:
		return c.gemini.SetKey(ctx, key)
	case OpenCode:
		return c.opencode.SetKey(ctx, key)
	default:
		return fmt.Errorf("oracle: unknown provider %q", provider)
	}
}

// SetDefaultProvider stores the provider Prompt tries first. An unset value
// means Gemini goes first.
func (c *Client) SetDefaultProvider(ctx context.Context, provider Provider) error {
	switch provider {
	case Gemini, OpenCode:
		c.config.Set(defaultProviderKey, string(provider))
		return c.config.Save()
	default:
		return fmt.Errorf("oracle: unknown provider %q", provider)
	}
}

func (c *Client) Prompt(ctx context.Context, prompt string) (string, error) {
	def := Provider(c.config.GetString(defaultProviderKey))
	switch def {
	case "", Gemini, OpenCode:
	default:
		return "", fmt.Errorf("oracle: unknown default provider %q", def)
	}

	first, second := c.gemini.Prompt, c.opencode.Prompt
	if def == OpenCode {
		first, second = second, first
	}

	text, err := first(ctx, prompt)
	if err == nil {
		return text, nil
	}

	text, fallbackErr := second(ctx, prompt)
	if fallbackErr == nil {
		return text, nil
	}

	return "", errors.Join(err, fallbackErr)
}
