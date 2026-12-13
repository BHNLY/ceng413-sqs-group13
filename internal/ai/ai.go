// Package ai talks to VibeHub's AI gateway, an OpenAI-compatible API that the
// platform fronts with a budget-capped key per service. Nothing in this package
// holds a key: it is read from the environment (VK_LLM_*) at start-up.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

var (
	// ErrBusy means the gateway or our own limiter asked us to slow down.
	ErrBusy = errors.New("ai: busy, try again in a moment")
	// ErrUnavailable covers every other gateway failure (budget used up, key
	// blocked, model not allowed, network). Details go to the log, not the user.
	ErrUnavailable = errors.New("ai: temporarily unavailable")
)

// Assistant is what the HTTP layer needs. Tests replace it with a fake.
type Assistant interface {
	Complete(ctx context.Context, system, user string) (string, error)
	Model() string
	Models() []string
}

// Client is the gateway client.
type Client struct {
	key, base string
	model     string
	models    []string
	http      *http.Client
	lim       *limiter
}

// FromEnv builds a client from VK_LLM_API_KEY, VK_LLM_BASE_URL and
// VK_AVAILABLE_LLM_MODELS. It returns nil when AI is not enabled for the
// service, so the app starts normally with the AI features switched off.
func FromEnv() Assistant {
	key := os.Getenv("VK_LLM_API_KEY")
	if key == "" {
		return nil
	}
	base := strings.TrimRight(os.Getenv("VK_LLM_BASE_URL"), "/")
	if base == "" {
		base = "https://api.openai.com"
	}
	if !strings.HasSuffix(base, "/v1") {
		base += "/v1"
	}
	var models []string
	if raw := os.Getenv("VK_AVAILABLE_LLM_MODELS"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &models); err != nil {
			log.Print("ai: VK_AVAILABLE_LLM_MODELS is not valid JSON, ignoring it")
			models = nil
		}
	}
	return &Client{
		key: key, base: base, models: models,
		model: pickModel(os.Getenv("AI_MODEL"), models),
		http:  &http.Client{Timeout: 60 * time.Second},
		lim:   newLimiter(20, time.Minute),
	}
}

// pickModel uses the preferred model only when the platform allows it,
// otherwise the first allowed one. Without a list it falls back to a default.
func pickModel(preferred string, allowed []string) string {
	if len(allowed) == 0 {
		if preferred != "" {
			return preferred
		}
		return "gpt-4o-mini"
	}
	for _, m := range allowed {
		if m == preferred {
			return m
		}
	}
	return allowed[0]
}

func (c *Client) Model() string    { return c.model }
func (c *Client) Models() []string { return c.models }

// Complete sends one system and one user message and returns the reply text.
func (c *Client) Complete(ctx context.Context, system, user string) (string, error) {
	if !c.lim.allow() {
		return "", ErrBusy
	}
	body, _ := json.Marshal(map[string]any{
		"model": c.model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
		"max_completion_tokens": 1200, // cost guardrail
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		log.Printf("ai: request failed: %T", err) // never the URL or headers
		return "", ErrUnavailable
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode == http.StatusTooManyRequests {
		return "", ErrBusy
	}
	if res.StatusCode != http.StatusOK {
		log.Printf("ai: gateway status %d (model %s)", res.StatusCode, c.model) // status and model only
		return "", ErrUnavailable
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Choices) == 0 {
		return "", ErrUnavailable
	}
	return out.Choices[0].Message.Content, nil
}

// limiter caps how many AI calls the service makes per window, to protect the budget.
type limiter struct {
	mu     sync.Mutex
	n      int
	window time.Duration
	times  []time.Time
}

func newLimiter(n int, window time.Duration) *limiter { return &limiter{n: n, window: window} }

func (l *limiter) allow() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	keep := l.times[:0]
	for _, t := range l.times {
		if now.Sub(t) < l.window {
			keep = append(keep, t)
		}
	}
	l.times = keep
	if len(l.times) >= l.n {
		return false
	}
	l.times = append(l.times, now)
	return true
}

// ExtractJSON pulls the JSON value out of a model reply, which may be wrapped
// in a code fence or have text around it, and decodes it into v.
func ExtractJSON(reply string, v any) error {
	s := strings.TrimSpace(reply)
	if i := strings.Index(s, "```"); i >= 0 {
		s = s[i+3:]
		s = strings.TrimPrefix(s, "json")
		if j := strings.Index(s, "```"); j >= 0 {
			s = s[:j]
		}
	}
	start := strings.IndexAny(s, "{[")
	end := strings.LastIndexAny(s, "}]")
	if start < 0 || end < start {
		return fmt.Errorf("no JSON in reply")
	}
	return json.Unmarshal([]byte(s[start:end+1]), v)
}
