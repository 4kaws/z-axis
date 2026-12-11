package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"zaxis/internal/engine"
	"zaxis/internal/snippet"
	"zaxis/internal/stuck"
)

func TestParseInterspersed(t *testing.T) {
	cases := []struct {
		args   []string
		words  []string
		lang   string
		asJSON bool
	}{
		{[]string{"reverse", "a", "list"}, []string{"reverse", "a", "list"}, "", false},
		{[]string{"--lang", "python", "reverse", "list", "--json"}, []string{"reverse", "list"}, "python", true},
		{[]string{"reverse", "--lang=go", "list"}, []string{"reverse", "list"}, "go", false},
		{[]string{"--json", "--", "-1", "--lang"}, []string{"-1", "--lang"}, "", true},
		{[]string{"--lang", "lua", "--", "how to split a string"}, []string{"how to split a string"}, "lua", false},
	}
	for _, c := range cases {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		lang := fs.String("lang", "", "")
		asJSON := fs.Bool("json", false, "")
		words, err := parseInterspersed(fs, c.args)
		if err != nil {
			t.Fatalf("%q: %v", c.args, err)
		}
		if !reflect.DeepEqual(words, c.words) || *lang != c.lang || *asJSON != c.asJSON {
			t.Errorf("%q: words %q lang %q json %v", c.args, words, *lang, *asJSON)
		}
	}
}

func TestStuckRefusesAModelOffThisComputer(t *testing.T) {
	var out, errb bytes.Buffer
	code := run([]string{"search", "--stuck", "--model-url", "https://api.openai.com/v1", "--json", "--context", "-", "how", "to", "sort"}, &out, &errb)
	if code != 2 || out.Len() != 0 || !strings.Contains(errb.String(), "isn't local") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out.String(), errb.String())
	}
}

// The model's words go under "stuck", next to the snippets, never inside one.
func TestStuckJSONKeepsTheModelApart(t *testing.T) {
	s := snippet.Snippet{ID: "so:1:1", Code: "xs[::-1]", URL: "https://stackoverflow.com/a/1"}
	s.Attribution = s.Credit()
	raw, err := json.Marshal(output{
		Result: engine.Result{Query: "q", Snippets: []snippet.Snippet{s}},
		Stuck:  &stuck.Report{Model: "m", Summary: "a summary", Notes: map[string]string{"so:1:1": "a note"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	json.Unmarshal(raw, &got)
	if _, ok := got["snippets"]; !ok {
		t.Errorf("no snippets: %s", raw)
	}
	if !strings.Contains(string(got["stuck"]), `"notes":{"so:1:1":"a note"}`) || strings.Contains(string(got["snippets"]), "a note") {
		t.Errorf("json = %s", raw)
	}
	plain, _ := json.Marshal(output{Result: engine.Result{Query: "q"}})
	if strings.Contains(string(plain), "stuck") {
		t.Errorf("without --stuck there's no stuck field: %s", plain)
	}
}

func TestCheckModel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"choices":[{"message":{"content":"OK"},"finish_reason":"length"}]}`))
	}))
	defer srv.Close()
	var out, errb bytes.Buffer
	if code := run([]string{"check-model", "--model-url", srv.URL + "/v1", "--model", "tiny", "--json"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s %s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), `"ok":true`) || !strings.Contains(out.String(), `"model":"tiny"`) {
		t.Errorf("out = %s", out.String())
	}
	srv.Close()
	out.Reset()
	if code := run([]string{"check-model", "--model-url", srv.URL + "/v1", "--json"}, &out, &errb); code != 1 || !strings.Contains(out.String(), `"ok":false`) {
		t.Errorf("a server that's gone: exit %d, %s", code, out.String())
	}
}
