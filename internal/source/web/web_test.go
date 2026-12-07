package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"zaxis/internal/lang"
	"zaxis/internal/license"
	"zaxis/internal/source"
)

type fakeFinder []Page

func (f fakeFinder) Find(context.Context, source.Query) ([]Page, error) { return f, nil }

func TestSearchCopiesCodeFromPages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tutorial":
			w.Write([]byte(`<html><head><title>Reversing lists | Tutorial</title></head><body>
				<pre>print("unrelated setup")</pre>
				<pre><code>items.reverse()</code></pre>
				<pre>for x in reversed(items):
    print(x)</pre></body></html>`))
		case "/nocode":
			w.Write([]byte(`<html><title>Prose only</title><p>No code here.</p></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	py, _ := lang.Lookup("python")
	s := &Source{
		AllowPrivate:  true,
		BlocksPerPage: 2,
		Finder: fakeFinder{
			{URL: srv.URL + "/tutorial#section"},
			{URL: srv.URL + "/tutorial"}, // same page again
			{URL: "https://stackoverflow.com/questions/1"},
			{URL: "javascript:alert(1)"},
			{URL: srv.URL + "/nocode"},
			{URL: srv.URL + "/missing"},
		},
	}
	got, err := s.Search(context.Background(), source.Query{Keywords: []string{"reverse", "list"}, Lang: py})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d snippets, want the 2 best blocks of the one page with code: %+v", len(got), got)
	}
	for _, sn := range got {
		if sn.URL != srv.URL+"/tutorial" || sn.Title != "Reversing lists | Tutorial" || sn.Source != "web" {
			t.Errorf("snippet = %+v", sn)
		}
		if strings.Contains(sn.Code, "unrelated") {
			t.Errorf("the block that doesn't mention reversing should rank last and be dropped")
		}
		if sn.License.Kind != license.Unknown {
			t.Errorf("an unknown site's license should be unknown, got %+v", sn.License)
		}
	}
	if got[0].Code != "items.reverse()" || got[0].Part != 2 || got[0].Parts != 3 {
		t.Errorf("first = %+v", got[0])
	}
}

func TestUsable(t *testing.T) {
	s := &Source{}
	cases := map[string]bool{
		"https://developer.mozilla.org/en-US/docs/Web/JavaScript#x": true,
		"http://example.com/a":                  true,
		"ftp://example.com/file":                false,
		"https://user:pass@example.com/":        false,
		"http://localhost:8080/admin":           false,
		"http://127.0.0.1/":                     false,
		"http://192.168.1.10/":                  false,
		"http://[::1]/":                         false,
		"http://intranet/":                      false,
		"https://gist.github.com/someone/abc":   false,
		"https://www.youtube.com/watch?v=xyz":   false,
		"https://cooking.stackexchange.com/q/1": false,
	}
	for raw, want := range cases {
		if _, ok := s.usable(raw); ok != want {
			t.Errorf("usable(%q) = %v, want %v", raw, ok, want)
		}
	}
}

func TestLicenseFor(t *testing.T) {
	if l := licenseFor("https://developer.mozilla.org/en-US/docs/Web/API/fetch"); l.SPDX != "CC0-1.0" || l.NeedsCredit() {
		t.Errorf("MDN code samples are CC0: %+v", l)
	}
	if l := licenseFor("https://docs.python.org/3/library/os.html"); l.SPDX != "0BSD" {
		t.Errorf("Python docs: %+v", l)
	}
	if l := licenseFor("https://someblog.dev/post"); l.Kind != license.Unknown || !l.NeedsCredit() {
		t.Errorf("a blog's license is unknown and keeps its credit: %+v", l)
	}
}
