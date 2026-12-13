package ai

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFromEnvDisabledWithoutKey(t *testing.T) {
	t.Setenv("VK_LLM_API_KEY", "")
	if FromEnv() != nil {
		t.Fatal("AI must be off when VK_LLM_API_KEY is not set")
	}
}

func TestFromEnvModelAndBase(t *testing.T) {
	t.Setenv("VK_LLM_API_KEY", "test-key-not-real")
	t.Setenv("VK_LLM_BASE_URL", "http://gateway:4000/")
	t.Setenv("VK_AVAILABLE_LLM_MODELS", `["m-a","m-b"]`)
	t.Setenv("AI_MODEL", "m-b")
	c := FromEnv().(*Client)
	if c.base != "http://gateway:4000/v1" || c.Model() != "m-b" {
		t.Fatalf("base=%q model=%q", c.base, c.Model())
	}
	t.Setenv("AI_MODEL", "not-allowed")
	if m := FromEnv().Model(); m != "m-a" {
		t.Fatalf("a model outside the allowed list must fall back to the first one, got %q", m)
	}
}

func TestCompleteSendsKeyAndMapsErrors(t *testing.T) {
	var gotAuth, gotPath string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"hello"}}]}`))
	}))
	defer srv.Close()
	t.Setenv("VK_LLM_API_KEY", "test-key-not-real")
	t.Setenv("VK_LLM_BASE_URL", srv.URL)
	c := FromEnv()

	out, err := c.Complete(context.Background(), "sys", "user")
	if err != nil || out != "hello" {
		t.Fatalf("Complete = %q, %v", out, err)
	}
	if gotAuth != "Bearer test-key-not-real" || gotPath != "/v1/chat/completions" {
		t.Fatalf("auth=%q path=%q", gotAuth, gotPath)
	}

	status = http.StatusTooManyRequests
	if _, err := c.Complete(context.Background(), "s", "u"); !errors.Is(err, ErrBusy) {
		t.Fatalf("429 must map to ErrBusy, got %v", err)
	}
	status = http.StatusForbidden // budget used up, key blocked, model not allowed
	_, err = c.Complete(context.Background(), "s", "u")
	if !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), "test-key-not-real") {
		t.Fatalf("other statuses must map to ErrUnavailable without details, got %v", err)
	}
}

func TestLimiter(t *testing.T) {
	l := newLimiter(2, 50*time.Millisecond)
	if !l.allow() || !l.allow() || l.allow() {
		t.Fatal("limiter should allow exactly 2 calls per window")
	}
	time.Sleep(60 * time.Millisecond)
	if !l.allow() {
		t.Fatal("limiter should allow again after the window")
	}
}
