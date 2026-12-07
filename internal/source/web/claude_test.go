package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"zaxis/internal/lang"
	"zaxis/internal/source"
)

// A paused turn followed by the final answer, as the Messages API sends them.
var replies = []string{
	`{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","stop_reason":"pause_turn","stop_sequence":null,
	  "usage":{"input_tokens":10,"output_tokens":5},
	  "content":[
	    {"type":"server_tool_use","id":"srvtoolu_1","name":"web_search","input":{"query":"python reverse list"}},
	    {"type":"web_search_tool_result","tool_use_id":"srvtoolu_1","content":[
	      {"type":"web_search_result","url":"https://example.com/reverse","title":"Reverse a list","encrypted_content":"x","page_age":null},
	      {"type":"web_search_result","url":"https://docs.python.org/3/tutorial/datastructures.html","title":"Data Structures","encrypted_content":"y","page_age":null}]}]}`,
	`{"id":"msg_2","type":"message","role":"assistant","model":"claude-opus-5-5","stop_reason":"end_turn","stop_sequence":null,
	  "usage":{"input_tokens":10,"output_tokens":5},
	  "content":[{"type":"text","text":"https://docs.python.org/3/tutorial/datastructures.html.\nhttps://realpython.com/python-reverse-list/"}]}`,
}

func TestClaudeFinder(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		json.Unmarshal(raw, &body)
		bodies = append(bodies, body)
		if r.Header.Get("anthropic-beta") != "server-side-fallback-2026-07-01" {
			t.Errorf("anthropic-beta = %q", r.Header.Get("anthropic-beta"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(replies[len(bodies)-1]))
	}))
	defer srv.Close()

	f := &ClaudeFinder{Client: anthropic.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("test"))}
	py, _ := lang.Lookup("python")
	pages, err := f.Find(context.Background(), source.Query{Text: "how do I reverse a list", Lang: py})
	if err != nil {
		t.Fatal(err)
	}

	if len(bodies) != 2 {
		t.Fatalf("made %d requests, want 2 (the paused turn must be resumed)", len(bodies))
	}
	first := bodies[0]
	if first["model"] != DefaultModel || first["fallbacks"] != "default" {
		t.Errorf("model = %v, fallbacks = %v", first["model"], first["fallbacks"])
	}
	tool := first["tools"].([]any)[0].(map[string]any)
	if tool["type"] != "web_search_20260209" || tool["max_uses"] != float64(3) {
		t.Errorf("tool = %v", tool)
	}
	if effort := first["output_config"].(map[string]any)["effort"]; effort != "low" {
		t.Errorf("effort = %v", effort)
	}
	if msgs := bodies[1]["messages"].([]any); len(msgs) != 2 {
		t.Errorf("the resumed request should carry the paused assistant turn; got %d messages", len(msgs))
	}

	var urls []string
	for _, p := range pages {
		urls = append(urls, p.URL)
	}
	want := []string{
		"https://docs.python.org/3/tutorial/datastructures.html", // Claude's picks first, trailing "." trimmed
		"https://realpython.com/python-reverse-list/",
		"https://example.com/reverse", // then the rest of the search results
		"https://docs.python.org/3/tutorial/datastructures.html",
	}
	if !reflect.DeepEqual(urls, want) {
		t.Errorf("urls = %q\nwant %q", urls, want)
	}
	if pages[0].Title != "Data Structures" {
		t.Errorf("a picked page should borrow its search result's title, got %q", pages[0].Title)
	}
}
