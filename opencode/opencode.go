package opencode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/ricomonster/daedalus/config"
)

const (
	name        = "opencode"
	opencodeKey = "OPENCODE_API_KEY"
	model       = "deepseek-v4.1-flash"
	opencodeURL = "https://opencode.ai/inference/openai/v1/chat/completions"
)

var ErrKeyNotProvided = errors.New("opencode key not found")

type (
	chatRequest struct {
		Model    string        `json:"model"`
		Messages []chatMessage `json:"messages"`
	}
	chatMessage struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	chatResponse struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
)

type Client struct {
	config *config.Config
	url    string
}

// New takes an optional URL that overrides the endpoint. Tests use it.
func New(co *config.Config, url ...string) *Client {
	c := &Client{config: co, url: opencodeURL}
	if len(url) > 0 {
		c.url = url[0]
	}
	return c
}

func (c *Client) Name() string {
	return name
}

func (c *Client) SetKey(ctx context.Context, key string) error {
	c.config.Set(opencodeKey, key)
	return c.config.Save()
}

func (c *Client) Prompt(ctx context.Context, prompt string) (string, error) {
	key := c.config.GetString(opencodeKey)
	if key == "" {
		return "", ErrKeyNotProvided
	}

	body, err := json.Marshal(chatRequest{
		Model:    model,
		Messages: []chatMessage{{Role: "user", Content: prompt}},
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	text, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("opencode: status %d: %s", resp.StatusCode, text)
	}

	var reply chatResponse
	if err := json.Unmarshal(text, &reply); err != nil {
		return "", err
	}
	if len(reply.Choices) == 0 {
		return "", errors.New("opencode: empty choices")
	}

	return reply.Choices[0].Message.Content, nil
}
