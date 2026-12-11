package daedalus

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"syscall"
	"testing"
	"time"

	"google.golang.org/genai"

	"github.com/ricomonster/daedalus/gemini"
)

func TestGetCommitMessageSuccessSkipsFallback(t *testing.T) {
	primary := &fakePrompt{fn: func(ctx context.Context, prompt string) (string, error) {
		return "feat: add thing", nil
	}}
	fallback := &fakePrompt{}
	var notices []string
	svc := NewStylusService(nil, primary, &Fallback{
		Model:  fallback,
		Notify: func(reason string) { notices = append(notices, reason) },
	})

	got, err := svc.GetCommitMessage(context.Background(), sampleChanges(), false)
	if err != nil {
		t.Fatal(err)
	}
	if got != "feat: add thing" {
		t.Fatalf("got %q", got)
	}
	if fallback.calls != 0 || len(notices) != 0 {
		t.Fatalf("fallback calls=%d notices=%v", fallback.calls, notices)
	}
	if strings.Contains(primary.prompts[0], "Use exactly one line") {
		t.Fatalf("one-line suffix present: %q", primary.prompts[0])
	}
}

func TestGetCommitMessageEmptySuccessSkipsFallback(t *testing.T) {
	primary := &fakePrompt{fn: func(ctx context.Context, prompt string) (string, error) {
		return "", nil
	}}
	fallback := &fakePrompt{}
	var notices []string
	svc := NewStylusService(nil, primary, &Fallback{
		Model:  fallback,
		Notify: func(reason string) { notices = append(notices, reason) },
	})

	got, err := svc.GetCommitMessage(context.Background(), sampleChanges(), false)
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatalf("got %q, want empty success", got)
	}
	if fallback.calls != 0 || len(notices) != 0 {
		t.Fatalf("fallback calls=%d notices=%v", fallback.calls, notices)
	}
}

func TestGetCommitMessageUnavailableFallsBack(t *testing.T) {
	gemErr := genai.APIError{Code: 503, Message: "<html>overloaded</html>"}
	primary := &fakePrompt{fn: func(ctx context.Context, prompt string) (string, error) {
		return "", gemErr
	}}
	fallback := &fakePrompt{fn: func(ctx context.Context, prompt string) (string, error) {
		return "feat: from opencode", nil
	}}
	var notices []string
	svc := NewStylusService(nil, primary, &Fallback{
		Model:  fallback,
		Notify: func(reason string) { notices = append(notices, reason) },
	})
	changes := sampleChanges()

	got, err := svc.GetCommitMessage(context.Background(), changes, true)
	if err != nil {
		t.Fatal(err)
	}
	if got != "feat: from opencode" {
		t.Fatalf("got %q", got)
	}
	if fallback.calls != 1 || primary.calls != 1 {
		t.Fatalf("primary=%d fallback=%d", primary.calls, fallback.calls)
	}
	if len(notices) != 1 || notices[0] != "unavailable" {
		t.Fatalf("notices = %v", notices)
	}
	want := commitPrompt(changes, true)
	if primary.prompts[0] != want || fallback.prompts[0] != want {
		t.Fatalf("primary %q\nfallback %q\nwant %q", primary.prompts[0], fallback.prompts[0], want)
	}
}

func TestGetCommitMessageNilFallback(t *testing.T) {
	sentinel := errors.New("gemini down")
	parent := context.Background()
	primary := &fakePrompt{fn: func(ctx context.Context, prompt string) (string, error) {
		if ctx != parent {
			t.Errorf("context = %v, want parent", ctx)
		}
		if _, ok := ctx.Deadline(); ok {
			t.Error("nil fallback set a deadline")
		}
		return "", sentinel
	}}
	svc := NewStylusService(nil, primary, nil)
	if svc.primaryTimeout != 45*time.Second {
		t.Fatalf("primaryTimeout = %s, want 45s", svc.primaryTimeout)
	}

	_, err := svc.GetCommitMessage(parent, sampleChanges(), false)
	if err != sentinel {
		t.Fatalf("got %v, want identical error", err)
	}
	if primary.calls != 1 {
		t.Fatalf("primary calls = %d", primary.calls)
	}
}

func TestGetCommitMessageIneligible(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{"canceled", context.Canceled},
		{"key", gemini.ErrKeyNotProvided},
		{"400", genai.APIError{Code: 400, Message: "bad"}},
		{"401", genai.APIError{Code: 401, Message: "unauthorized"}},
		{"403", genai.APIError{Code: 403, Message: "forbidden"}},
		{"404", genai.APIError{Code: 404, Message: "missing"}},
		{"500", genai.APIError{Code: 500, Message: "internal"}},
		{"502", genai.APIError{Code: 502, Message: "bad gateway"}},
		{"refused", &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}},
		{"dns", &net.DNSError{Err: "no such host", Name: "generativelanguage.googleapis.com", IsNotFound: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			primary := &fakePrompt{fn: func(ctx context.Context, prompt string) (string, error) {
				return "", tt.err
			}}
			fallback := &fakePrompt{}
			var notices []string
			svc := NewStylusService(nil, primary, &Fallback{
				Model:  fallback,
				Notify: func(reason string) { notices = append(notices, reason) },
			})

			_, err := svc.GetCommitMessage(context.Background(), sampleChanges(), false)
			if err == nil || err.Error() != tt.err.Error() {
				t.Fatalf("got %v, want identical %v", err, tt.err)
			}
			if fallback.calls != 0 || len(notices) != 0 {
				t.Fatalf("fallback calls=%d notices=%v", fallback.calls, notices)
			}
		})
	}
}

func TestGetCommitMessageCanceledParent(t *testing.T) {
	gemErr := genai.APIError{Code: 503, Message: "down"}
	parent, cancel := context.WithCancel(context.Background())
	cancel()
	primary := &fakePrompt{fn: func(ctx context.Context, prompt string) (string, error) {
		return "", gemErr
	}}
	fallback := &fakePrompt{}
	var notices []string
	svc := NewStylusService(nil, primary, &Fallback{
		Model:  fallback,
		Notify: func(reason string) { notices = append(notices, reason) },
	})

	_, err := svc.GetCommitMessage(parent, sampleChanges(), false)
	if err == nil || err.Error() != gemErr.Error() {
		t.Fatalf("got %v, want identical %v", err, gemErr)
	}
	if fallback.calls != 0 || len(notices) != 0 {
		t.Fatalf("fallback calls=%d notices=%v", fallback.calls, notices)
	}
}

func TestGetCommitMessageHangingPrimary(t *testing.T) {
	parent := context.Background()
	primary := &fakePrompt{fn: func(ctx context.Context, prompt string) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}}
	fallback := &fakePrompt{fn: func(ctx context.Context, prompt string) (string, error) {
		if ctx != parent {
			t.Errorf("fallback context is not the parent")
		}
		if err := ctx.Err(); err != nil {
			t.Errorf("fallback context done: %v", err)
		}
		return "feat: from opencode", nil
	}}
	var notices []string
	svc := NewStylusService(nil, primary, &Fallback{
		Model:  fallback,
		Notify: func(reason string) { notices = append(notices, reason) },
	})
	svc.primaryTimeout = 50 * time.Millisecond

	got, err := svc.GetCommitMessage(parent, sampleChanges(), true)
	if err != nil {
		t.Fatal(err)
	}
	if got != "feat: from opencode" {
		t.Fatalf("got %q", got)
	}
	if fallback.calls != 1 {
		t.Fatalf("fallback calls = %d", fallback.calls)
	}
	if ctxErr := fallback.ctxs[0].Err(); ctxErr != nil {
		t.Fatalf("recorded fallback context done: %v", ctxErr)
	}
	if len(notices) != 1 || notices[0] != "timed out" {
		t.Fatalf("notices = %v", notices)
	}
	if primary.prompts[0] != fallback.prompts[0] {
		t.Fatalf("prompts differ\nprimary %q\nfallback %q", primary.prompts[0], fallback.prompts[0])
	}
	if !strings.Contains(fallback.prompts[0], "Use exactly one line: conventional commit subject only, no body or markdown.") {
		t.Fatalf("missing one-line suffix: %q", fallback.prompts[0])
	}
}

func TestGetCommitMessageBothFail(t *testing.T) {
	gemErr := genai.APIError{Code: 503, Message: "overloaded"}
	ocErr := errors.New("oc down")
	primary := &fakePrompt{fn: func(ctx context.Context, prompt string) (string, error) {
		return "", gemErr
	}}
	fallback := &fakePrompt{fn: func(ctx context.Context, prompt string) (string, error) {
		return "", ocErr
	}}
	svc := NewStylusService(nil, primary, &Fallback{
		Model:  fallback,
		Notify: func(string) {},
	})

	_, err := svc.GetCommitMessage(context.Background(), sampleChanges(), false)
	var got genai.APIError
	if !errors.As(err, &got) || got.Code != gemErr.Code || got.Message != gemErr.Message {
		t.Fatalf("gemini error not matchable: %v", err)
	}
	if !errors.Is(err, ocErr) {
		t.Fatalf("opencode error not matchable: %v", err)
	}
	want := "gemini: " + gemErr.Error() + "; opencode fallback: " + ocErr.Error()
	if err.Error() != want {
		t.Fatalf("err = %q, want %q", err, want)
	}
}

type fakePrompt struct {
	fn      func(ctx context.Context, prompt string) (string, error)
	calls   int
	prompts []string
	ctxs    []context.Context
}

func (f *fakePrompt) Prompt(ctx context.Context, prompt string) (string, error) {
	f.calls++
	f.prompts = append(f.prompts, prompt)
	f.ctxs = append(f.ctxs, ctx)
	if f.fn != nil {
		return f.fn(ctx, prompt)
	}
	return "", errors.New("unexpected prompt")
}

func sampleChanges() *Changes {
	return &Changes{Diff: "diff --git a/a.go", Files: []string{"a.go", "b.go"}}
}

func commitPrompt(changes *Changes, oneline bool) string {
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
	return prompt
}
