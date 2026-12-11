package gemini

import (
	"context"
	"errors"
	"net"
	"sync"

	"google.golang.org/genai"

	"github.com/ricomonster/daedalus/config"
)

var (
	name      = "gemini"
	geminiKey = "GOOGLE_API_KEY"
	model     = "gemini-3.1-flash-lite"
)

var ErrKeyNotProvided = errors.New("google key not found")

func Unavailable(err error) (reason string, ok bool) {
	var apiErr genai.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case 503:
			return "unavailable", true
		case 429:
			return "rate limited", true
		case 504:
			return "timed out", true
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed out", true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timed out", true
	}
	return "", false
}

type Client struct {
	config *config.Config
	client *genai.Client
	mu     sync.Mutex
}

func New(co *config.Config) *Client {
	return &Client{config: co}
}

func (c *Client) Name() string {
	return name
}

func (c *Client) SetKey(ctx context.Context, key string) error {
	c.config.Set(geminiKey, key)
	return c.config.Save()
}

func (c *Client) Prompt(ctx context.Context, prompt string) (string, error) {
	if c.client == nil {
		err := c.instantiate(ctx)
		if err != nil {
			return "", err
		}
	}

	result, err := c.client.Models.GenerateContent(
		ctx,
		model,
		genai.Text(prompt),
		nil,
	)
	if err != nil {
		return "", err
	}

	return result.Text(), nil
}

func (c *Client) instantiate(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client != nil {
		return nil
	}

	k := c.config.GetString(geminiKey)
	if k == "" {
		return ErrKeyNotProvided
	}

	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  k,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return err
	}

	c.client = client
	return nil
}
