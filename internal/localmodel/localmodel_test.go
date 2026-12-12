package localmodel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOnlyLocalServers(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost": true, "127.0.0.1": true, "::1": true, "0.0.0.0": true,
		"192.168.1.20": true, "10.0.0.5": true, "172.16.3.4": true, "fe80::1": true,
		"gpu-box": true, "gpu-box.local": true, "llm.lan": true, "ollama.internal": true, "pc.home.arpa": true,
		"api.openai.com": false, "8.8.8.8": false, "example.com": false, "localhost.example.com": false, "": false,
	} {
		if got := Local(host); got != want {
			t.Errorf("Local(%q) = %v, want %v", host, got, want)
		}
	}
	for _, u := range []string{"https://api.openai.com/v1", "http://8.8.8.8:11434/v1", "ftp://localhost/v1", "http://user:pw@localhost:11434/v1"} {
		if _, err := New(u, "m"); err == nil {
			t.Errorf("New(%q) should refuse it", u)
		}
	}
	c, err := New("", "")
	if err != nil || c.BaseURL != DefaultURL || c.Model != DefaultModel {
		t.Errorf("defaults: %+v, %v", c, err)
	}
}

func TestJSON(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		raw, _ := io.ReadAll(r.Body)
		json.Unmarshal(raw, &got)
		// A thinking model, and a fence around the JSON: both are removed.
		content := "<think>hmm</think>\n```json\n{\"a\": 1}\n```"
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"message": map[string]any{"role": "assistant", "content": content}, "finish_reason": "stop"}}})
	}))
	defer srv.Close()

	c, err := New(srv.URL+"/v1/", "qwen2.5-coder:7b")
	if err != nil {
		t.Fatal(err)
	}
	reply, err := c.JSON(context.Background(), "plan", map[string]any{"type": "object"}, []Message{{Role: "user", Content: "hi"}}, 50)
	if err != nil {
		t.Fatal(err)
	}
	if reply != `{"a": 1}` {
		t.Errorf("reply = %q", reply)
	}
	rf, _ := got["response_format"].(map[string]any)
	if got["model"] != "qwen2.5-coder:7b" || got["temperature"] != float64(0) || got["max_tokens"] != float64(50) || rf["type"] != "json_schema" {
		t.Errorf("request = %v", got)
	}
}

func TestErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		switch {
		case strings.Contains(string(raw), `"missing"`):
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":{"message":"model \"missing\" not found, try pulling it first"}}`))
		case strings.Contains(string(raw), `"broken"`):
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"error":"out of memory"}`))
		case strings.Contains(string(raw), `"cut"`):
			w.Write([]byte(`{"choices":[{"message":{"content":"{\"a\":"},"finish_reason":"length"}]}`))
		case strings.Contains(string(raw), `"slow"`):
			time.Sleep(300 * time.Millisecond)
		}
	}))
	defer srv.Close()

	ask := func(model string, d time.Duration) error {
		c, _ := New(srv.URL+"/v1", model)
		ctx, cancel := context.WithTimeout(context.Background(), d)
		defer cancel()
		_, err := c.JSON(ctx, "x", nil, nil, 0)
		return err
	}
	if err := ask("missing", time.Second); !errors.Is(err, ErrModelMissing) || !strings.Contains(err.Error(), "ollama pull missing") {
		t.Errorf("missing model: %v", err)
	}
	if err := ask("broken", time.Second); err == nil || !strings.Contains(err.Error(), "out of memory") {
		t.Errorf("server error: %v", err)
	}
	if err := ask("cut", time.Second); err == nil || !strings.Contains(err.Error(), "cut off") {
		t.Errorf("cut-off reply: %v", err)
	}
	if err := ask("slow", 50*time.Millisecond); err == nil || !strings.Contains(err.Error(), "didn't answer") {
		t.Errorf("timeout: %v", err)
	}

	srv.Close()
	if err := ask("any", time.Second); err == nil || !strings.Contains(err.Error(), "couldn't reach") {
		t.Errorf("no server: %v", err)
	}
}
