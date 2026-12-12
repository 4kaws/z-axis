// Package localmodel talks to a language model running on the user's own
// computer, through the OpenAI-compatible chat API that Ollama, LM Studio
// and llama.cpp's llama-server all offer. It never reaches the internet: New
// refuses a server that isn't on this computer or its local network, so code
// handed to the model stays on hardware the user controls.
package localmodel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// DefaultURL is Ollama's OpenAI-compatible endpoint. LM Studio listens on
// http://localhost:1234/v1 and llama-server on http://localhost:8080/v1.
const DefaultURL = "http://localhost:11434/v1"

// DefaultModel is the model asked for when none is named: 3.4 GB, so it
// fits a laptop, and the one measured in docs/stuck-eval.md.
const DefaultModel = "gemma3:4b"

// Client is one model on one local server.
type Client struct {
	BaseURL string // ends in /v1
	Model   string
	HTTP    *http.Client // nil means a client with no timeout of its own: pass a context deadline
}

// New checks that baseURL is a local server and returns a client for model.
func New(baseURL, model string) (*Client, error) {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = DefaultURL
	}
	if strings.TrimSpace(model) == "" {
		model = DefaultModel
	}
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("the local model's address %q isn't an http:// URL like %s", baseURL, DefaultURL)
	}
	if u.User != nil {
		return nil, errors.New("the local model's address can't carry a user name or password")
	}
	if !Local(u.Hostname()) {
		return nil, fmt.Errorf("the model must run on this computer or your own network, so your code never goes to an online service; %s isn't local", u.Hostname())
	}
	return &Client{BaseURL: strings.TrimRight(u.String(), "/"), Model: strings.TrimSpace(model)}, nil
}

// Local reports whether host is this computer or a private network: a
// loopback or private address, localhost, a bare machine name, or a name
// under .local, .lan, .internal or .home.arpa. It doesn't look the name up,
// so it guards against a mistyped address, not against your own DNS.
func Local(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()
	}
	if host == "localhost" || !strings.Contains(host, ".") {
		return true
	}
	for _, suffix := range []string{".localhost", ".local", ".lan", ".internal", ".home.arpa"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

// Message is one chat message.
type Message struct {
	Role    string `json:"role"` // "system" or "user"
	Content string `json:"content"`
}

// direct never goes through a proxy: a proxy set for the web could be
// elsewhere, and the code sent to the model must stay local.
var direct = &http.Client{Transport: &http.Transport{Proxy: nil}}

// ErrModelMissing means the server answered but doesn't have the model.
var ErrModelMissing = errors.New("model not installed")

// JSON sends the messages and returns the model's reply, which the server
// is asked to shape with schema (a JSON Schema object). The reply is only
// cleaned of a code fence or a <think> block around it; callers must still
// validate it.
func (c *Client) JSON(ctx context.Context, name string, schema map[string]any, msgs []Message, maxTokens int) (string, error) {
	body := map[string]any{
		"model":       c.Model,
		"messages":    msgs,
		"temperature": 0,
		"stream":      false,
		"response_format": map[string]any{
			"type":        "json_schema",
			"json_schema": map[string]any{"name": name, "strict": true, "schema": schema},
		},
	}
	if maxTokens > 0 {
		body["max_tokens"] = maxTokens
	}
	raw, err := c.post(ctx, body)
	if err != nil {
		return "", err
	}
	var resp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", fmt.Errorf("the local model's server sent something that isn't a chat reply: %w", err)
	}
	if len(resp.Choices) == 0 {
		return "", errors.New("the local model sent no reply")
	}
	if resp.Choices[0].FinishReason == "length" {
		return "", errors.New("the local model's reply was cut off")
	}
	return Unwrap(resp.Choices[0].Message.Content), nil
}

// Ping asks for a one-token reply: it loads the model into memory (which
// can take a while the first time) and says whether the server and model
// are there.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.post(ctx, map[string]any{
		"model":      c.Model,
		"messages":   []Message{{Role: "user", Content: "Reply with OK."}},
		"max_tokens": 1,
		"stream":     false,
	})
	return err
}

func (c *Client) post(ctx context.Context, body map[string]any) ([]byte, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := c.HTTP
	if client == nil {
		client = direct
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("the local model didn't answer within %s", time.Since(start).Round(time.Second))
		}
		return nil, fmt.Errorf("couldn't reach the local model at %s (is Ollama, LM Studio or llama-server running?)", c.BaseURL)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("the local model didn't answer within %s", time.Since(start).Round(time.Second))
		}
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		msg := serverError(raw)
		if resp.StatusCode == http.StatusNotFound || strings.Contains(strings.ToLower(msg), "not found") {
			return nil, fmt.Errorf("%w: the server at %s has no model %q (with Ollama: ollama pull %s)", ErrModelMissing, c.BaseURL, c.Model, c.Model)
		}
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return nil, fmt.Errorf("the local model's server said: %s (HTTP %d)", msg, resp.StatusCode)
	}
	return raw, nil
}

// serverError pulls the message out of an error reply, which servers shape
// as {"error":{"message":...}} or {"error":"..."}.
func serverError(raw []byte) string {
	var e struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(raw, &e) == nil && len(e.Error) > 0 {
		var s string
		if json.Unmarshal(e.Error, &s) == nil {
			return oneLine(s, 200)
		}
		var o struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(e.Error, &o) == nil {
			return oneLine(o.Message, 200)
		}
	}
	return oneLine(string(raw), 200)
}

var (
	thinkBlock = regexp.MustCompile(`(?s)^\s*<think>.*?</think>`)
	fence      = regexp.MustCompile("(?s)^\\s*```[a-zA-Z]*\\s*\n(.*?)\n?```\\s*$")
)

// Unwrap removes what some models put around a JSON reply even when asked
// not to: a <think>…</think> block before it, or a ```json fence.
func Unwrap(reply string) string {
	reply = thinkBlock.ReplaceAllString(reply, "")
	if m := fence.FindStringSubmatch(reply); m != nil {
		reply = m[1]
	}
	return strings.TrimSpace(reply)
}

// oneLine collapses whitespace and cuts s to at most n runes.
func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		s = string(r[:n-1]) + "…"
	}
	return s
}
