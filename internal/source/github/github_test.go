package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"zaxis/internal/lang"
	"zaxis/internal/license"
	"zaxis/internal/source"
)

func TestSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("missing token header")
		}
		switch r.URL.Path {
		case "/search/code":
			if q := r.URL.Query().Get("q"); q != `reverse list language:"Python"` {
				t.Errorf("q = %q", q)
			}
			w.Write([]byte(`{"items":[
				{"path":"src/a.py","html_url":"https://github.com/alice/tools/blob/main/src/a.py",
				 "repository":{"full_name":"alice/tools","owner":{"login":"alice","html_url":"https://github.com/alice"}},
				 "text_matches":[{"property":"content","fragment":"\ndef rev(xs):\n    return xs[::-1]\n"}]},
				{"path":"b.py","html_url":"https://github.com/bob/x/blob/main/b.py",
				 "repository":{"full_name":"bob/x","owner":{"login":"bob"}},
				 "text_matches":[{"property":"content","fragment":"xs.reverse()"}]},
				{"path":"c.py","html_url":"https://github.com/bob/x/blob/main/c.py",
				 "repository":{"full_name":"bob/x","owner":{"login":"bob"}},
				 "text_matches":[{"property":"path","fragment":"c.py"}]}]}`))
		case "/repos/alice/tools":
			w.Write([]byte(`{"stargazers_count":42,"license":{"spdx_id":"MIT","name":"MIT License"}}`))
		case "/repos/bob/x":
			w.Write([]byte(`{"stargazers_count":3,"license":null}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	py, _ := lang.Lookup("python")
	s := &Source{BaseURL: srv.URL, Token: "tok"}
	got, err := s.Search(context.Background(), source.Query{Keywords: []string{"reverse", "list"}, Lang: py})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d snippets, want 2 (the path-only match has no code)", len(got))
	}
	a, b := got[0], got[1]
	if a.Code != "def rev(xs):\n    return xs[::-1]" || a.License.SPDX != "MIT" || a.Votes != 42 || a.Author != "alice" {
		t.Errorf("first = %+v", a)
	}
	if b.License.Kind != license.None {
		t.Errorf("a repo without a license must be marked none (all rights reserved), got %+v", b.License)
	}
}

func TestNeedsToken(t *testing.T) {
	_, err := (&Source{}).Search(context.Background(), source.Query{Keywords: []string{"x"}})
	if !errors.Is(err, ErrNoToken) {
		t.Fatalf("err = %v", err)
	}
}
