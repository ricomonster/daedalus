package opencode

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestConstants(t *testing.T) {
	if KeyName != "OPENCODE_GO_API_KEY" {
		t.Fatalf("KeyName = %q", KeyName)
	}
	if ModelName != "OPENCODE_GO_MODEL" {
		t.Fatalf("ModelName = %q", ModelName)
	}
	if DefaultModel != "glm-5.3-flash" {
		t.Fatalf("DefaultModel = %q", DefaultModel)
	}
}

func TestPromptRequest(t *testing.T) {
	const (
		key   = "test-key"
		model = "test-model"
		ua    = "daedalus/test"
	)
	prompt := "line1\n\"quoted\""

	var got []captured
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		got = append(got, captured{
			method:  r.Method,
			path:    r.URL.Path,
			auth:    r.Header.Get("Authorization"),
			ctype:   r.Header.Get("Content-Type"),
			ua:      r.Header.Get("User-Agent"),
			session: r.Header.Get("x-opencode-session"),
			body:    body,
		})
		io.WriteString(w, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()

	c := New(key, model, ua)
	if c.url != "https://opencode.ai" {
		t.Fatalf("default url = %q", c.url)
	}
	other := New(key, model, ua)
	if c.session == other.session {
		t.Fatal("session id reused across clients")
	}
	c.url = srv.URL

	for range 2 {
		text, err := c.Prompt(context.Background(), prompt)
		if err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		if text != "ok" {
			t.Fatalf("text = %q", text)
		}
	}

	if len(got) != 2 {
		t.Fatalf("calls = %d, want 2", len(got))
	}
	sessionPattern := regexp.MustCompile(`^ses_[A-Z2-7]+$`)
	for i, req := range got {
		if req.method != http.MethodPost {
			t.Errorf("call %d method = %s", i, req.method)
		}
		if req.path != "/inference/go/openai/v1/chat/completions" {
			t.Errorf("call %d path = %s", i, req.path)
		}
		if req.auth != "Bearer "+key {
			t.Errorf("call %d auth = %q", i, req.auth)
		}
		if req.ctype != "application/json" {
			t.Errorf("call %d content-type = %q", i, req.ctype)
		}
		if req.ua != ua {
			t.Errorf("call %d user-agent = %q", i, req.ua)
		}
		if !sessionPattern.MatchString(req.session) {
			t.Errorf("call %d session = %q", i, req.session)
		}
		if req.session != got[0].session {
			t.Errorf("call %d session = %q, want %q", i, req.session, got[0].session)
		}
		assertChatBody(t, req.body, model, prompt)
	}
}

func TestPromptSuccess(t *testing.T) {
	payload, err := json.Marshal(map[string]any{
		"id": "resp-1",
		"choices": []any{
			map[string]any{
				"message": map[string]any{
					"role":              "assistant",
					"content":           "\n```\nfeat: add thing\n```\n",
					"reasoning_content": "hidden chain",
				},
				"finish_reason": "stop",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	c := clientFor(t, http.StatusOK, string(payload))
	text, err := c.Prompt(context.Background(), "prompt")
	if err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	want := "```\nfeat: add thing\n```"
	if text != want {
		t.Fatalf("text = %q, want %q", text, want)
	}
}

func TestPromptErrors(t *testing.T) {
	const key = "test-key"
	tests := []struct {
		name   string
		status int
		body   string
		want   string
		syntax bool
	}{
		{
			name:   "403",
			status: http.StatusForbidden,
			body:   "forbidden test-key",
			want:   "opencode go: HTTP 403: forbidden redacted",
		},
		{
			name:   "empty choices",
			status: http.StatusOK,
			body:   `{"choices":[]}`,
			want:   "opencode go: empty choices",
		},
		{
			name:   "empty content",
			status: http.StatusOK,
			body:   `{"choices":[{"message":{"content":" \n","reasoning_content":"hidden"},"finish_reason":"stop"}]}`,
			want:   "opencode go: empty content",
		},
		{
			name:   "length",
			status: http.StatusOK,
			body:   `{"choices":[{"message":{"content":"feat: partial","reasoning_content":"think"},"finish_reason":"length"}]}`,
			want:   "opencode go: finish_reason length",
		},
		{
			name:   "bad json",
			status: http.StatusOK,
			body:   `{`,
			want:   "opencode go:",
			syntax: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := clientFor(t, tt.status, tt.body)
			c.key = key
			text, err := c.Prompt(context.Background(), "prompt")
			if err == nil {
				t.Fatalf("text = %q, want error", text)
			}
			if text != "" {
				t.Fatalf("text = %q, want empty", text)
			}
			if strings.Contains(err.Error(), key) {
				t.Fatalf("error contains key: %q", err)
			}
			if tt.syntax {
				if !strings.HasPrefix(err.Error(), tt.want) {
					t.Fatalf("err = %q, want prefix %q", err, tt.want)
				}
				var syntax *json.SyntaxError
				if !errors.As(err, &syntax) {
					t.Fatalf("err = %v, want json syntax error", err)
				}
				return
			}
			if err.Error() != tt.want {
				t.Fatalf("err = %q, want %q", err, tt.want)
			}
		})
	}
}

func TestPromptDeadline(t *testing.T) {
	const key = "test-key"
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer func() {
		close(release)
		srv.Close()
	}()

	c := New(key, DefaultModel, "daedalus/test")
	c.url = srv.URL

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	text, err := c.Prompt(ctx, "prompt")
	if text != "" {
		t.Fatalf("text = %q, want empty", text)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want deadline exceeded", err)
	}
	if strings.Contains(err.Error(), key) {
		t.Fatalf("error contains key: %q", err)
	}
}

type captured struct {
	method  string
	path    string
	auth    string
	ctype   string
	ua      string
	session string
	body    []byte
}

func clientFor(t *testing.T, status int, body string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	c := New("test-key", DefaultModel, "daedalus/test")
	c.url = srv.URL
	return c
}

func assertChatBody(t *testing.T, body []byte, model, prompt string) {
	t.Helper()
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("body: %v\n%s", err, body)
	}
	for _, key := range []string{"stream", "max_tokens", "reasoning_effort"} {
		if _, ok := raw[key]; ok {
			t.Errorf("body contains %s", key)
		}
	}
	if raw["model"] != model {
		t.Errorf("model = %#v", raw["model"])
	}
	msgs, _ := raw["messages"].([]any)
	if len(msgs) != 1 {
		t.Fatalf("messages = %#v", raw["messages"])
	}
	msg, _ := msgs[0].(map[string]any)
	if msg["role"] != "user" || msg["content"] != prompt {
		t.Fatalf("message = %#v", msg)
	}
	if len(msg) != 2 {
		t.Fatalf("message fields = %#v", msg)
	}
}
