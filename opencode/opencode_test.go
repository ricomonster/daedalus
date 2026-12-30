package opencode_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ricomonster/daedalus/config"
	"github.com/ricomonster/daedalus/opencode"
)

func newTestConfig(t *testing.T) *config.Config {
	t.Helper()

	t.Setenv("HOME", t.TempDir())

	conf, err := config.New()
	if err != nil {
		t.Fatalf("config.New: %v", err)
	}

	return conf
}

func TestPromptOpencode(t *testing.T) {
	t.Run("sends request and returns first choice content", func(t *testing.T) {
		var gotAuth, gotType string
		var gotBody struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			gotType = r.Header.Get("Content-Type")
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"feat: add opencode package"}}]}`))
		}))
		defer srv.Close()

		conf := newTestConfig(t)
		conf.Set("OPENCODE_API_KEY", "oc_sk_test")

		got, err := opencode.New(conf, srv.URL).Prompt(context.Background(), "write a commit message")
		if err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		if got != "feat: add opencode package" {
			t.Errorf("content = %q, want %q", got, "feat: add opencode package")
		}
		if gotAuth != "Bearer oc_sk_test" {
			t.Errorf("Authorization = %q, want %q", gotAuth, "Bearer oc_sk_test")
		}
		if gotType != "application/json" {
			t.Errorf("Content-Type = %q, want %q", gotType, "application/json")
		}
		if gotBody.Model != "deepseek-v4.1-flash" {
			t.Errorf("model = %q, want %q", gotBody.Model, "deepseek-v4.1-flash")
		}
		if len(gotBody.Messages) != 1 || gotBody.Messages[0].Role != "user" || gotBody.Messages[0].Content != "write a commit message" {
			t.Errorf("messages = %+v, want one user message with the prompt", gotBody.Messages)
		}
	})

	t.Run("error status includes status code and body", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "quota exceeded", http.StatusForbidden)
		}))
		defer srv.Close()

		conf := newTestConfig(t)
		conf.Set("OPENCODE_API_KEY", "oc_sk_test")

		_, err := opencode.New(conf, srv.URL).Prompt(context.Background(), "hi")
		if err == nil {
			t.Fatal("Prompt: want error, got nil")
		}
		if !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "quota exceeded") {
			t.Errorf("error = %q, want the status code and the response body in the error text", err)
		}
	})

	t.Run("empty choices returns an error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"choices":[]}`))
		}))
		defer srv.Close()

		conf := newTestConfig(t)
		conf.Set("OPENCODE_API_KEY", "oc_sk_test")

		if _, err := opencode.New(conf, srv.URL).Prompt(context.Background(), "hi"); err == nil {
			t.Fatal("Prompt: want error, got nil")
		}
	})
}
