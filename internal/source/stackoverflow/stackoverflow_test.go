package stackoverflow

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"zaxis/internal/lang"
	"zaxis/internal/license"
	"zaxis/internal/source"
)

// fakeAPI answers /similar, /search/advanced and /questions/{ids}/answers.
func fakeAPI(t *testing.T, similarFails bool) (*httptest.Server, *[]string) {
	var answerPaths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if !strings.HasSuffix(r.URL.Path, "/answers") && q.Get("tagged") != "python" {
			t.Errorf("%s: tagged = %q", r.URL.Path, q.Get("tagged"))
		}
		switch {
		case r.URL.Path == "/similar":
			if similarFails {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"error_id":500,"error_name":"internal_error","error_message":"boom"}`))
				return
			}
			if q.Get("title") != "how do I reverse a list" {
				t.Errorf("/similar title = %q", q.Get("title"))
			}
			w.Write([]byte(`{"items":[
				{"question_id":2,"title":"Reverse a list &quot;in place&quot;","score":1,"answer_count":2},
				{"question_id":5,"title":"How do I reverse a string?","score":900,"answer_count":3},
				{"question_id":6,"title":"Reverse a list, unanswered","score":0,"answer_count":0}]}`))
		case r.URL.Path == "/search/advanced":
			if q.Get("q") != "reverse list" || q.Get("answers") != "1" {
				t.Errorf("/search/advanced q=%q answers=%q", q.Get("q"), q.Get("answers"))
			}
			w.Write([]byte(`{"items":[
				{"question_id":3940128,"title":"How do I reverse a list or loop over it backwards?","score":1415,"answer_count":18},
				{"question_id":7,"title":"Getting key with maximum value in dictionary?","score":1474,"answer_count":29},
				{"question_id":2,"title":"Reverse a list &quot;in place&quot;","score":1,"answer_count":2}]}`))
		case strings.HasSuffix(r.URL.Path, "/answers"):
			answerPaths = append(answerPaths, r.URL.Path)
			if q.Get("filter") != "withbody" {
				t.Errorf("answers must be fetched with filter=withbody")
			}
			w.Write([]byte(`{"items":[
				{"answer_id":3940137,"question_id":3940128,"score":1500,"is_accepted":true,"content_license":"CC BY-SA 4.0",
				 "owner":{"display_name":"Greg H&#246;gill","link":"https://stackoverflow.com/users/893"},
				 "body":"<pre><code>xs[::-1]</code></pre><p>or</p><pre><code>list(reversed(xs))</code></pre>"},
				{"answer_id":12,"question_id":5,"score":800,"content_license":"CC BY-SA 4.0",
				 "body":"<pre><code>s[::-1]</code></pre><pre><code>Hello world</code></pre><pre class=\"lang-cpp\"><code>std::reverse(s.begin(), s.end());</code></pre><pre><code>b = s[1:]</code></pre><pre><code>c = s[2:]</code></pre><pre><code>d = s[3:]</code></pre>"},
				{"answer_id":10,"question_id":2,"score":7,"is_accepted":false,"creation_date":1262304000,
				 "owner":{"display_name":"old"},"body":"<pre><code>xs.reverse()</code></pre>"},
				{"answer_id":11,"question_id":2,"score":3,"body":"<p>no code here</p>"}]}`))
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	return srv, &answerPaths
}

func TestSearch(t *testing.T) {
	srv, answerPaths := fakeAPI(t, false)
	defer srv.Close()

	py, _ := lang.Lookup("python")
	s := &Source{BaseURL: srv.URL, Questions: 3}
	got, err := s.Search(context.Background(), source.Query{
		Text: "how do I reverse a list", Keywords: []string{"reverse", "list"}, Lang: py,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Title match first: both "reverse a list" questions, then "reverse a
	// string". The popular but unrelated dictionary question and the
	// unanswered one are left out.
	if want := []string{"/questions/3940128;2;5/answers"}; !reflect.DeepEqual(*answerPaths, want) {
		t.Errorf("answers fetched for %q, want %q", *answerPaths, want)
	}
	if len(got) != 6 {
		t.Fatalf("got %d snippets, want 6 (2 + 1 + 3 blocks, the last answer capped at 3): %+v", len(got), got)
	}

	first := got[0]
	if first.Code != "xs[::-1]" || first.URL != "https://stackoverflow.com/a/3940137" ||
		first.Author != "Greg Högill" || !first.Accepted || first.Votes != 1500 ||
		first.Part != 1 || first.Parts != 2 || first.Rank != 0 {
		t.Errorf("first snippet = %+v", first)
	}
	if first.License.SPDX != "CC-BY-SA-4.0" {
		t.Errorf("license = %+v", first.License)
	}

	old := got[2]
	if old.Title != `Reverse a list "in place"` || old.Rank != 1 {
		t.Errorf("old snippet = %+v", old)
	}
	if old.License.SPDX != "CC-BY-SA-2.5" || old.License.Kind != license.ShareAlike {
		t.Errorf("a 2010 answer without content_license should be CC BY-SA 2.5, got %+v", old.License)
	}
	// Output ("Hello world") and the C++ block are skipped; the cap of 3
	// counts only kept blocks, and Part stays the block's place in the answer.
	if b := got[4]; b.Code != "b = s[1:]" || b.Part != 4 || b.Parts != 6 {
		t.Errorf("second kept block = %+v", b)
	}
	if last := got[5]; last.Code != "c = s[2:]" || last.Part != 5 || last.Parts != 6 {
		t.Errorf("last snippet = %+v", last)
	}
}

func TestSearchSurvivesOneFailedEndpoint(t *testing.T) {
	srv, _ := fakeAPI(t, true)
	defer srv.Close()

	py, _ := lang.Lookup("python")
	got, err := (&Source{BaseURL: srv.URL}).Search(context.Background(), source.Query{
		Text: "how do I reverse a list", Keywords: []string{"reverse", "list"}, Lang: py,
	})
	if err != nil || len(got) == 0 {
		t.Fatalf("with /similar down, keyword search alone should still answer: %v, %d snippets", err, len(got))
	}
}

func TestSearchAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error_id":502,"error_name":"throttle_violation","error_message":"too many requests from this IP"}`))
	}))
	defer srv.Close()

	_, err := (&Source{BaseURL: srv.URL}).Search(context.Background(), source.Query{Text: "x", Keywords: []string{"x"}})
	if err == nil || !strings.Contains(err.Error(), "ZAXIS_STACKEXCHANGE_KEY") {
		t.Fatalf("want a throttle error that mentions the key, got %v", err)
	}
}
