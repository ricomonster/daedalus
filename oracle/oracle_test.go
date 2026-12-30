package oracle_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ricomonster/daedalus/config"
	"github.com/ricomonster/daedalus/gemini"
	"github.com/ricomonster/daedalus/opencode"
	"github.com/ricomonster/daedalus/oracle"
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

func TestPromptFallback(t *testing.T) {
	t.Run("gemini failure falls back to opencode", func(t *testing.T) {
		hits := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"feat: fall back to opencode"}}]}`))
		}))
		defer srv.Close()

		conf := newTestConfig(t)
		conf.Set("OPENCODE_API_KEY", "oc_sk_test")

		got, err := oracle.New(conf, srv.URL).Prompt(context.Background(), "hi")
		if err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		if got != "feat: fall back to opencode" {
			t.Errorf("content = %q, want %q", got, "feat: fall back to opencode")
		}
		if hits != 1 {
			t.Errorf("server hits = %d, want 1", hits)
		}
	})

	t.Run("both providers fail returns both errors", func(t *testing.T) {
		conf := newTestConfig(t)

		_, err := oracle.New(conf).Prompt(context.Background(), "hi")
		if err == nil {
			t.Fatal("Prompt: want error, got nil")
		}
		if !errors.Is(err, gemini.ErrKeyNotProvided) {
			t.Errorf("err = %v, want gemini.ErrKeyNotProvided", err)
		}
		if !errors.Is(err, opencode.ErrKeyNotProvided) {
			t.Errorf("err = %v, want opencode.ErrKeyNotProvided", err)
		}
	})
}

func TestPromptOrder(t *testing.T) {
	t.Run("default opencode tries opencode first", func(t *testing.T) {
		conf := newTestConfig(t)
		conf.Set("DEFAULT_PROVIDER", "opencode")

		_, err := oracle.New(conf).Prompt(context.Background(), "hi")
		if err == nil {
			t.Fatal("Prompt: want error, got nil")
		}

		joined, ok := err.(interface{ Unwrap() []error })
		if !ok {
			t.Fatalf("Prompt: error %T does not unwrap to []error", err)
		}
		errs := joined.Unwrap()
		if len(errs) != 2 {
			t.Fatalf("unwrapped errors = %d, want 2", len(errs))
		}
		if !errors.Is(errs[0], opencode.ErrKeyNotProvided) {
			t.Errorf("first error = %v, want opencode.ErrKeyNotProvided", errs[0])
		}
		if !errors.Is(errs[1], gemini.ErrKeyNotProvided) {
			t.Errorf("second error = %v, want gemini.ErrKeyNotProvided", errs[1])
		}
	})
	t.Run("no default tries gemini first", func(t *testing.T) {
		conf := newTestConfig(t)

		_, err := oracle.New(conf).Prompt(context.Background(), "hi")
		if err == nil {
			t.Fatal("Prompt: want error, got nil")
		}

		joined, ok := err.(interface{ Unwrap() []error })
		if !ok {
			t.Fatalf("Prompt: error %T does not unwrap to []error", err)
		}
		errs := joined.Unwrap()
		if len(errs) != 2 {
			t.Fatalf("unwrapped errors = %d, want 2", len(errs))
		}
		if !errors.Is(errs[0], gemini.ErrKeyNotProvided) {
			t.Errorf("first error = %v, want gemini.ErrKeyNotProvided", errs[0])
		}
		if !errors.Is(errs[1], opencode.ErrKeyNotProvided) {
			t.Errorf("second error = %v, want opencode.ErrKeyNotProvided", errs[1])
		}
	})
	t.Run("default gemini tries gemini first", func(t *testing.T) {
		conf := newTestConfig(t)
		conf.Set("DEFAULT_PROVIDER", "gemini")

		_, err := oracle.New(conf).Prompt(context.Background(), "hi")
		if err == nil {
			t.Fatal("Prompt: want error, got nil")
		}

		joined, ok := err.(interface{ Unwrap() []error })
		if !ok {
			t.Fatalf("Prompt: error %T does not unwrap to []error", err)
		}
		errs := joined.Unwrap()
		if len(errs) != 2 {
			t.Fatalf("unwrapped errors = %d, want 2", len(errs))
		}
		if !errors.Is(errs[0], gemini.ErrKeyNotProvided) {
			t.Errorf("first error = %v, want gemini.ErrKeyNotProvided", errs[0])
		}
		if !errors.Is(errs[1], opencode.ErrKeyNotProvided) {
			t.Errorf("second error = %v, want opencode.ErrKeyNotProvided", errs[1])
		}
	})
	t.Run("default opencode returns the opencode answer", func(t *testing.T) {
		hits := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"feat: opencode first"}}]}`))
		}))
		defer srv.Close()

		conf := newTestConfig(t)
		conf.Set("DEFAULT_PROVIDER", "opencode")
		conf.Set("OPENCODE_API_KEY", "oc_sk_test")

		got, err := oracle.New(conf, srv.URL).Prompt(context.Background(), "hi")
		if err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		if got != "feat: opencode first" {
			t.Errorf("content = %q, want %q", got, "feat: opencode first")
		}
		if hits != 1 {
			t.Errorf("server hits = %d, want 1", hits)
		}
	})

	t.Run("default gemini falls back to opencode", func(t *testing.T) {
		hits := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"feat: gemini default fallback"}}]}`))
		}))
		defer srv.Close()

		conf := newTestConfig(t)
		conf.Set("DEFAULT_PROVIDER", "gemini")
		conf.Set("OPENCODE_API_KEY", "oc_sk_test")

		got, err := oracle.New(conf, srv.URL).Prompt(context.Background(), "hi")
		if err != nil {
			t.Fatalf("Prompt: %v", err)
		}
		if got != "feat: gemini default fallback" {
			t.Errorf("content = %q, want %q", got, "feat: gemini default fallback")
		}
		if hits != 1 {
			t.Errorf("server hits = %d, want 1", hits)
		}
	})

	t.Run("unknown stored default provider returns an error", func(t *testing.T) {
		conf := newTestConfig(t)
		conf.Set("DEFAULT_PROVIDER", "nope")

		_, err := oracle.New(conf).Prompt(context.Background(), "hi")
		if err == nil {
			t.Fatal("Prompt: want error for unknown stored default provider, got nil")
		}
		if want := `oracle: unknown default provider "nope"`; err.Error() != want {
			t.Errorf("err = %q, want %q", err.Error(), want)
		}
	})
}

func TestSetDefaultProvider(t *testing.T) {
	t.Run("SetDefaultProvider persists the default", func(t *testing.T) {
		conf := newTestConfig(t)

		if err := oracle.New(conf).SetDefaultProvider(context.Background(), oracle.OpenCode); err != nil {
			t.Fatalf("SetDefaultProvider: %v", err)
		}

		reread, err := config.New()
		if err != nil {
			t.Fatalf("config.New: %v", err)
		}
		if got := reread.GetString("DEFAULT_PROVIDER"); got != "opencode" {
			t.Errorf("DEFAULT_PROVIDER = %q, want %q", got, "opencode")
		}
	})

	t.Run("SetDefaultProvider rejects an unknown provider", func(t *testing.T) {
		conf := newTestConfig(t)

		err := oracle.New(conf).SetDefaultProvider(context.Background(), oracle.Provider("nope"))
		if err == nil {
			t.Fatal("SetDefaultProvider: want error for unknown provider, got nil")
		}
	})
}

func TestSetKeys(t *testing.T) {
	t.Run("SetKey persists the gemini key", func(t *testing.T) {
		conf := newTestConfig(t)

		if err := oracle.New(conf).SetKey(context.Background(), oracle.Gemini, "gk_test"); err != nil {
			t.Fatalf("SetKey: %v", err)
		}

		reread, err := config.New()
		if err != nil {
			t.Fatalf("config.New: %v", err)
		}
		if got := reread.GetString("GOOGLE_API_KEY"); got != "gk_test" {
			t.Errorf("GOOGLE_API_KEY = %q, want %q", got, "gk_test")
		}
	})

	t.Run("SetKey persists the opencode key", func(t *testing.T) {
		conf := newTestConfig(t)

		if err := oracle.New(conf).SetKey(context.Background(), oracle.OpenCode, "oc_sk_test"); err != nil {
			t.Fatalf("SetKey: %v", err)
		}

		reread, err := config.New()
		if err != nil {
			t.Fatalf("config.New: %v", err)
		}
		if got := reread.GetString("OPENCODE_API_KEY"); got != "oc_sk_test" {
			t.Errorf("OPENCODE_API_KEY = %q, want %q", got, "oc_sk_test")
		}
	})

	t.Run("SetKey rejects an unknown provider", func(t *testing.T) {
		conf := newTestConfig(t)

		err := oracle.New(conf).SetKey(context.Background(), oracle.Provider("nope"), "k_test")
		if err == nil {
			t.Fatal("SetKey: want error for unknown provider, got nil")
		}
	})
}
