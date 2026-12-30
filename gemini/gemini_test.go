package gemini

import (
	"context"
	"fmt"
	"net"
	"syscall"
	"testing"

	"google.golang.org/genai"
)

func TestUnavailable(t *testing.T) {
	timeoutNet := timeoutError("i/o timeout")
	tests := []struct {
		name   string
		err    error
		reason string
		ok     bool
	}{
		{"503", genai.APIError{Code: 503, Message: "unavailable"}, "unavailable", true},
		{"429 html", genai.APIError{Code: 429, Message: "<html><body>slow down</body></html>", Status: "429 Too Many Requests"}, "rate limited", true},
		{"504", genai.APIError{Code: 504, Message: "<html>gateway timeout</html>"}, "timed out", true},
		{"deadline", context.DeadlineExceeded, "timed out", true},
		{"net timeout", timeoutNet, "timed out", true},
		{"dns timeout", &net.DNSError{Err: "i/o timeout", Name: "generativelanguage.googleapis.com", IsTimeout: true}, "timed out", true},

		{"canceled", context.Canceled, "", false},
		{"key", ErrKeyNotProvided, "", false},
		{"400", genai.APIError{Code: 400, Message: "bad request"}, "", false},
		{"401", genai.APIError{Code: 401, Message: "unauthorized"}, "", false},
		{"403", genai.APIError{Code: 403, Message: "forbidden"}, "", false},
		{"404", genai.APIError{Code: 404, Message: "missing"}, "", false},
		{"500", genai.APIError{Code: 500, Message: "internal"}, "", false},
		{"502", genai.APIError{Code: 502, Message: "<html>bad gateway</html>"}, "", false},
		{"refused", &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}, "", false},
		{"dns", &net.DNSError{Err: "no such host", Name: "generativelanguage.googleapis.com", IsNotFound: true}, "", false},
		{"nil", nil, "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertUnavailable(t, tt.err, tt.reason, tt.ok)
		})
		if tt.err == nil {
			continue
		}
		t.Run(tt.name+" wrapped", func(t *testing.T) {
			assertUnavailable(t, fmt.Errorf("generate: %w", tt.err), tt.reason, tt.ok)
		})
	}
}

func assertUnavailable(t *testing.T, err error, reason string, ok bool) {
	t.Helper()
	gotReason, gotOK := Unavailable(err)
	if gotOK != ok || gotReason != reason {
		t.Fatalf("Unavailable(%v) = %q, %v; want %q, %v", err, gotReason, gotOK, reason, ok)
	}
}

type timeoutError string

func (e timeoutError) Error() string   { return string(e) }
func (e timeoutError) Timeout() bool   { return true }
func (e timeoutError) Temporary() bool { return true }
