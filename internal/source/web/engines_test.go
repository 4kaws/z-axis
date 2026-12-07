package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"zaxis/internal/codectx"
	"zaxis/internal/lang"
	"zaxis/internal/source"
)

func pyQuery(text string) source.Query {
	py, _ := lang.Lookup("python")
	return source.Query{Text: text, Lang: py}
}

func TestSearchPhrase(t *testing.T) {
	cases := map[string]string{
		"reverse a list":        "python reverse a list -site:stackoverflow.com -site:github.com",
		"reverse a Python list": "reverse a Python list -site:stackoverflow.com -site:github.com",
		"py3 read a file":       "python py3 read a file -site:stackoverflow.com -site:github.com",
	}
	for text, want := range cases {
		if got := SearchPhrase(pyQuery(text)); got != want {
			t.Errorf("SearchPhrase(%q) = %q, want %q", text, got, want)
		}
	}
	if got := SearchPhrase(source.Query{Text: "regex for email"}); got != "regex for email -site:stackoverflow.com -site:github.com" {
		t.Errorf("no language: %q", got)
	}

	// A library the code around the cursor leans on goes into the phrase.
	q := pyQuery("remove duplicate rows")
	q.Context = codectx.Read("import pandas as pd\ndf = pd.read_csv(p)\ndf = pd.concat([df])\n", 3, "python")
	if got := SearchPhrase(q); got != "python pandas remove duplicate rows -site:stackoverflow.com -site:github.com" {
		t.Errorf("with pandas in use: %q", got)
	}
	q.Text = "remove duplicates in pandas"
	if got := SearchPhrase(q); got != "python remove duplicates in pandas -site:stackoverflow.com -site:github.com" {
		t.Errorf("a question that names the library: %q", got)
	}
	q = pyQuery("reverse a list")
	q.Context = codectx.Read("import pandas as pd\ndf = pd.read_csv(p)\n\n", 3, "python")
	if got := SearchPhrase(q); got != "python reverse a list -site:stackoverflow.com -site:github.com" {
		t.Errorf("one use isn't enough to change a web search: %q", got)
	}
}

const ddgPage = `<div class="results">
<div class="result results_links web-result result--ad"><h2 class="result__title">
  <a rel="nofollow" class="result__a" href="https://duckduckgo.com/y.js?ad_domain=ads.example&amp;u3=x">Buy a course</a></h2></div>
<div class="result results_links web-result"><h2 class="result__title">
  <a rel="nofollow" class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Frealpython.com%2Fpython%2Dreverse%2Dlist%2F&amp;rut=abc">Reverse Python Lists: <b>Beyond</b> .reverse() &amp; reversed()</a></h2>
  <a class="result__snippet" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Frealpython.com%2Fpython%2Dreverse%2Dlist%2F">snippet</a></div>
<div class="result results_links web-result"><h2 class="result__title">
  <a class="result__a" rel="nofollow" href="https://docs.python.org/3/tutorial/datastructures.html">5. Data Structures</a></h2></div>
</div>`

func TestDuckDuckGo(t *testing.T) {
	var got []string
	limited := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		got = append(got, r.Method+" "+r.URL.Path+" "+r.PostForm.Get("q"))
		if limited {
			w.WriteHeader(http.StatusAccepted)
			w.Write([]byte(`<div class="anomaly-modal__title">Unfortunately, bots use DuckDuckGo too.</div>`))
			return
		}
		w.Write([]byte(ddgPage))
	}))
	defer srv.Close()

	d := &DuckDuckGo{BaseURL: srv.URL}
	pages, err := d.Find(context.Background(), pyQuery("reverse a list"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Page{
		{URL: "https://realpython.com/python-reverse-list/", Title: "Reverse Python Lists: Beyond .reverse() & reversed()"},
		{URL: "https://docs.python.org/3/tutorial/datastructures.html", Title: "5. Data Structures"},
	}
	if !reflect.DeepEqual(pages, want) {
		t.Errorf("pages = %+v\nwant %+v", pages, want)
	}
	if got[0] != "POST /html/ python reverse a list -site:stackoverflow.com -site:github.com" {
		t.Errorf("request = %q", got[0])
	}

	limited = true
	if _, err := d.Find(context.Background(), pyQuery("sort a dict")); !errors.Is(err, ErrSearchLimited) {
		t.Errorf("a CAPTCHA page should be reported as ErrSearchLimited, got %v", err)
	}
}

func TestSearXNG(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" || r.URL.Query().Get("format") != "json" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Write([]byte(`{"results":[{"url":"https://realpython.com/python-reverse-list/","title":"Reverse Python Lists"}]}`))
	}))
	defer srv.Close()

	pages, err := (&SearXNG{BaseURL: srv.URL + "/"}).Find(context.Background(), pyQuery("reverse a list"))
	if err != nil || len(pages) != 1 || pages[0].Title != "Reverse Python Lists" {
		t.Fatalf("pages = %+v, err = %v", pages, err)
	}
	if _, err := (&SearXNG{BaseURL: srv.URL + "/off"}).Find(context.Background(), pyQuery("x")); err == nil {
		t.Error("a 403 should explain that JSON output is off")
	}
}

func TestBrave(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Subscription-Token") != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{"web":{"results":[{"url":"https://realpython.com/python-reverse-list/","title":"How to <strong>Reverse</strong> a List"}]}}`))
	}))
	defer srv.Close()

	pages, err := (&Brave{BaseURL: srv.URL, Key: "secret"}).Find(context.Background(), pyQuery("reverse a list"))
	if err != nil || len(pages) != 1 || pages[0].Title != "How to Reverse a List" {
		t.Fatalf("pages = %+v, err = %v", pages, err)
	}
	if _, err := (&Brave{BaseURL: srv.URL, Key: "wrong"}).Find(context.Background(), pyQuery("x")); err == nil {
		t.Error("a rejected key should be an error")
	}
}
