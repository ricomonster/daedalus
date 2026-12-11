package opencode

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	KeyName      = "OPENCODE_GO_API_KEY"
	ModelName    = "OPENCODE_GO_MODEL"
	DefaultModel = "glm-5.3-flash"

	defaultURL = "https://opencode.ai"
	chatPath   = "/inference/go/openai/v1/chat/completions"
)

type Client struct {
	url, key, model, userAgent, session string
}

func New(key, model, userAgent string) *Client {
	return &Client{
		url:       defaultURL,
		key:       key,
		model:     model,
		userAgent: userAgent,
		session:   "ses_" + rand.Text(),
	}
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []chatChoice `json:"choices"`
}

type chatChoice struct {
	Message      chatResponseMessage `json:"message"`
	FinishReason string              `json:"finish_reason"`
}

type chatResponseMessage struct {
	Content string `json:"content"`
}

func (c *Client) Prompt(ctx context.Context, prompt string) (string, error) {
	payload, err := json.Marshal(chatRequest{
		Model:    c.model,
		Messages: []chatMessage{{Role: "user", Content: prompt}},
	})
	if err != nil {
		return "", fmt.Errorf("opencode go: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+chatPath, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("opencode go: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("x-opencode-session", c.session)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("opencode go: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("opencode go: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("opencode go: HTTP %d: %s", resp.StatusCode, c.excerpt(body))
	}

	var decoded chatResponse
	if err := json.Unmarshal(body, &decoded); err != nil {
		return "", fmt.Errorf("opencode go: %w", err)
	}
	if len(decoded.Choices) == 0 {
		return "", errors.New("opencode go: empty choices")
	}
	choice := decoded.Choices[0]
	if choice.FinishReason == "length" {
		return "", errors.New("opencode go: finish_reason length")
	}
	text := strings.TrimSpace(choice.Message.Content)
	if text == "" {
		return "", errors.New("opencode go: empty content")
	}
	return text, nil
}

func (c *Client) excerpt(b []byte) string {
	s := strings.TrimSpace(string(b))
	if c.key != "" {
		s = strings.ReplaceAll(s, c.key, "redacted")
	}
	r := []rune(s)
	if len(r) > 200 {
		s = string(r[:200])
	}
	return s
}
