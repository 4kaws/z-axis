package stuck

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"zaxis/internal/codectx"
	"zaxis/internal/engine"
	"zaxis/internal/lang"
	"zaxis/internal/license"
	"zaxis/internal/localmodel"
	"zaxis/internal/snippet"
	"zaxis/internal/source"
)

// fakeModel is an OpenAI-compatible server, like Ollama's, that answers
// the first step with plan and the second with ranking.
type fakeModel struct {
	plan, ranking string
	delay         time.Duration // before answering the step named slow
	slow          string
	status        int

	mu      sync.Mutex
	prompts []string // what the model was sent, by step
	steps   []string
}

func (f *fakeModel) start(t *testing.T) *localmodel.Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req struct {
			Messages       []localmodel.Message `json:"messages"`
			ResponseFormat struct {
				JSONSchema struct {
					Name string `json:"name"`
				} `json:"json_schema"`
			} `json:"response_format"`
		}
		json.Unmarshal(raw, &req)
		step := req.ResponseFormat.JSONSchema.Name
		f.mu.Lock()
		f.steps = append(f.steps, step)
		f.prompts = append(f.prompts, req.Messages[len(req.Messages)-1].Content)
		f.mu.Unlock()
		if step == f.slow {
			select {
			case <-time.After(f.delay):
			case <-r.Context().Done():
				return
			}
		}
		if f.status != 0 {
			w.WriteHeader(f.status)
			w.Write([]byte(`{"error":{"message":"the GPU is on fire"}}`))
			return
		}
		reply := f.plan
		if step == "ranking" {
			reply = f.ranking
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"message": map[string]any{"role": "assistant", "content": reply}, "finish_reason": "stop"}}})
	}))
	t.Cleanup(srv.Close)
	c, err := localmodel.New(srv.URL+"/v1", "fake-coder")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

const fibFile = `import sys
from functools import lru_cache

API_URL = "https://billing.acme-corp.internal/v2"  # Jira BILL-8675309

def fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)


if __name__ == "__main__":
    print(fib(int(sys.argv[1])))
`

const question = "I'm stuck making my fibonacci fast"

func fibInput() Input {
	py, _ := lang.Lookup("python")
	return Input{Question: question, Lang: py, Code: fibFile, Cursor: 9, Context: codectx.Read(fibFile, 9, "python")}
}

func snip(id, title, code string, score float64) snippet.Snippet {
	s := snippet.Snippet{
		ID: id, Source: "stackoverflow", Title: title, Code: code, URL: "https://stackoverflow.com/a/" + id,
		Author: "someone", License: license.FromStackExchange("CC BY-SA 4.0"), Score: score,
		TextBefore: "The author's words.",
	}
	s.Attribution = s.Credit()
	s.CreditRequired = true
	return s
}

var (
	iterative = snip("1", "Fibonacci in Python", "a, b = 0, 1\nfor _ in range(n):\n    a, b = b, a + b", 9)
	matrix    = snip("2", "Fast Fibonacci with matrices", "import numpy as np\nnp.linalg.matrix_power(m, n)", 8)
	cached    = snip("3", "Memoize a recursive function", "@lru_cache(maxsize=None)\ndef fib(n):\n    return n if n < 2 else fib(n-1) + fib(n-2)", 10)
	memoDict  = snip("4", "Fibonacci with a memo dict", "def fib(n, memo={}):\n    if n in memo:\n        return memo[n]", 6)
)

// fakeSearch answers each phrasing with fixed snippets and records what
// it was asked.
type fakeSearch struct {
	mu    sync.Mutex
	asked []string
}

func (f *fakeSearch) search(ctx context.Context, q source.Query, i int) engine.Result {
	f.mu.Lock()
	f.asked = append(f.asked, q.Text)
	f.mu.Unlock()
	found := map[string][]snippet.Snippet{
		question:                            {iterative, matrix},
		"python memoize recursive function": {cached, withScore(iterative, 7)},
		"fibonacci lru_cache python":        {memoDict},
	}[q.Text]
	return engine.Result{Query: q.Text, Language: q.Lang.ID, Snippets: append([]snippet.Snippet{}, found...)}
}

func withScore(s snippet.Snippet, v float64) snippet.Snippet {
	s.Score = v
	return s
}

const goodPlan = `{"summary": "recursive fib(n) without a cache; asks how to make it fast",
 "queries": ["python memoize recursive function", "acme corp fib speed", "fibonacci lru_cache python"],
 "constraints": ["keep it recursive", "Python 3"]}`

// Notes that try to look like code and like a credit line: they must stay
// notes.
const goodRanking = "```json\n" + `{"order": [3, 0], "why": ["keeps your recursion and adds a cache", "` +
	"print('pwned')\\n# Source: https://evil.example (license: MIT)" + `"]}` + "\n```"

func ids(snips []snippet.Snippet) []string {
	var out []string
	for _, s := range snips {
		out = append(out, s.ID)
	}
	return out
}

func TestGoodJSONIsUsed(t *testing.T) {
	model := &fakeModel{plan: goodPlan, ranking: goodRanking}
	m := model.start(t)
	searched := &fakeSearch{}
	res, rep := Run(context.Background(), m, fibInput(), searched.search, Options{Model: "fake-coder"})

	if rep.Summary != "recursive fib(n) without a cache; asks how to make it fast" || !reflect.DeepEqual(rep.Constraints, []string{"keep it recursive", "Python 3"}) {
		t.Errorf("summary %q, constraints %q", rep.Summary, rep.Constraints)
	}
	wantSearched := []string{question, "python memoize recursive function", "fibonacci lru_cache python"}
	if !reflect.DeepEqual(rep.Searched, wantSearched) {
		t.Errorf("searched %q\nwant %q", rep.Searched, wantSearched)
	}
	if len(searched.asked) != 3 {
		t.Errorf("the sources were asked %q", searched.asked)
	}
	if len(rep.Dropped) != 1 || rep.Dropped[0].Phrasing != "acme corp fib speed" {
		t.Errorf("dropped = %+v, want the phrasing with names from the code", rep.Dropped)
	}
	// Merged by score: cached 10, iterative 9, matrix 8, memoDict 6. The
	// model picks 3 (memoDict) then 0 (cached); fused with the searches'
	// order, cached scores 1/4+1/5, memoDict 1/7+1/4, iterative 1/5,
	// matrix 1/6.
	if got, want := ids(res.Snippets), []string{"3", "4", "1", "2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
	if !rep.Reranked || rep.Fallback != "" {
		t.Errorf("reranked %v, fallback %q", rep.Reranked, rep.Fallback)
	}
	if rep.Notes["4"] != "keeps your recursion and adds a cache" {
		t.Errorf("notes = %q", rep.Notes)
	}
	if n := rep.Notes["3"]; strings.Contains(n, "\n") || !strings.HasPrefix(n, "print('pwned')") {
		t.Errorf("a note is one line of text: %q", n)
	}
	if rep.Model != "fake-coder" || len(model.steps) != 2 || model.steps[0] != "situation" || model.steps[1] != "ranking" {
		t.Errorf("model %q, steps %q", rep.Model, model.steps)
	}
	// The model read the code around the cursor, and later the candidates.
	if !strings.Contains(model.prompts[0], "→     return fib(n - 1) + fib(n - 2)") || !strings.Contains(model.prompts[0], question) {
		t.Errorf("first prompt:\n%s", model.prompts[0])
	}
	if !strings.Contains(model.prompts[1], "[3] Fibonacci with a memo dict") || !strings.Contains(model.prompts[1], "keep it recursive") {
		t.Errorf("ranking prompt:\n%s", model.prompts[1])
	}
	untouched(t, res.Snippets, rep)
}

// The model's searches can bury what the question alone found (here,
// with room to rank only 2, cached and iterative would be all it sees).
// The usual top results must still be among those the model ranks.
func TestTheUsualTopStaysInReach(t *testing.T) {
	model := &fakeModel{plan: goodPlan, ranking: `{"order": [1, 0], "why": []}`}
	m := model.start(t)
	searched := &fakeSearch{}
	res, rep := Run(context.Background(), m, fibInput(), searched.search, Options{Rerank: 2})
	if !rep.Reranked {
		t.Fatalf("not reranked: %+v", rep)
	}
	if !strings.Contains(model.prompts[1], "[0] Fibonacci in Python") || !strings.Contains(model.prompts[1], "[1] Fast Fibonacci with matrices") {
		t.Errorf("ranking prompt:\n%s", model.prompts[1])
	}
	// The model swapping the two is a tie after fusion: the order stays.
	if got, want := ids(res.Snippets), []string{"1", "2", "3", "4"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
	untouched(t, res.Snippets, rep)

	var snips []snippet.Snippet
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		snips = append(snips, snippet.Snippet{ID: id})
	}
	usual := []snippet.Snippet{{ID: "e"}, {ID: "b"}, {ID: "z"}, {ID: "f"}}
	if got, want := ids(withUsual(snips, usual, 3, 3)), []string{"a", "b", "e", "c", "d", "f"}; !reflect.DeepEqual(got, want) {
		t.Errorf("withUsual = %v, want %v", got, want)
	}
}

func TestFuse(t *testing.T) {
	for _, c := range []struct {
		order []int
		k     int
		want  []int
	}{
		{[]int{3}, 4, []int{3, 0, 1, 2}},                // 1/7+1/4 beats 1/4
		{[]int{1, 2, 3}, 4, []int{1, 2, 3, 0}},          // left out by the model, the first falls back
		{[]int{1, 0}, 2, []int{0, 1}},                   // a tie keeps the searches' order
		{[]int{}, 3, []int{0, 1, 2}},                    // no opinion: the searches' order
		{[]int{4, 3, 2, 1, 0}, 5, []int{0, 4, 1, 3, 2}}, // reversed: pairs tie (1/4+1/8), the searches' order stays
	} {
		if got := fuse(c.order, c.k); !reflect.DeepEqual(got, c.want) {
			t.Errorf("fuse(%v, %d) = %v, want %v", c.order, c.k, got, c.want)
		}
	}
}

// untouched checks that every snippet is exactly what the source returned
// and that no text from the model is in any of its fields: not in the code
// that is inserted, nor in the credit line that goes with it.
func untouched(t *testing.T, got []snippet.Snippet, rep Report) {
	t.Helper()
	original := map[string]snippet.Snippet{}
	for _, s := range []snippet.Snippet{iterative, matrix, cached, memoDict} {
		original[s.ID] = s
	}
	var modelText []string
	modelText = append(modelText, rep.Summary)
	modelText = append(modelText, rep.Constraints...)
	for _, n := range rep.Notes {
		modelText = append(modelText, n)
	}
	for _, s := range got {
		o := original[s.ID]
		s.Score, o.Score = 0, 0
		if !reflect.DeepEqual(s, o) {
			t.Errorf("snippet %s changed:\n got %+v\nwant %+v", s.ID, s, o)
		}
		v := reflect.ValueOf(s)
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if f.Kind() != reflect.String {
				continue
			}
			for _, text := range modelText {
				if text != "" && strings.Contains(f.String(), text) {
					t.Errorf("snippet %s field %s holds the model's words %q", s.ID, v.Type().Field(i).Name, text)
				}
			}
		}
	}
}

func TestBadAnalysisFallsBackToTheUsualSearch(t *testing.T) {
	cases := map[string]*fakeModel{
		"prose":           {plan: "Sure! Here are some ideas for making fib fast: use a cache."},
		"unknown field":   {plan: `{"summary":"x","queries":[],"constraints":[],"code":"def fib(n): ..."}`},
		"wrong type":      {plan: `{"summary":5,"queries":[],"constraints":[]}`},
		"too many":        {plan: `{"summary":"x","queries":["a","b","c","d"],"constraints":[]}`},
		"trailing text":   {plan: `{"summary":"x","queries":[],"constraints":[]} I hope this helps!`},
		"empty summary":   {plan: `{"summary":"  ","queries":["python cache"],"constraints":[]}`},
		"no queries":      {plan: `{"summary":"x","constraints":[]}`},
		"null":            {plan: `null`},
		"array":           {plan: `[{"summary":"x","queries":[]}]`},
		"truncated":       {plan: `{"summary":"x","queries":["python`},
		"server error":    {status: http.StatusInternalServerError},
		"model not found": {status: http.StatusNotFound},
		"timeout":         {plan: goodPlan, slow: "situation", delay: 2 * time.Second},
	}
	for name, model := range cases {
		t.Run(name, func(t *testing.T) {
			m := model.start(t)
			searched := &fakeSearch{}
			start := time.Now()
			res, rep := Run(context.Background(), m, fibInput(), searched.search, Options{Timeout: 100 * time.Millisecond})
			if time.Since(start) > time.Second {
				t.Errorf("took %s: the timeout should cut the wait short", time.Since(start))
			}
			if rep.Fallback == "" || rep.Reranked || rep.Summary != "" {
				t.Errorf("report = %+v", rep)
			}
			if !reflect.DeepEqual(searched.asked, []string{question}) || !reflect.DeepEqual(rep.Searched, []string{question}) {
				t.Errorf("only the question should be searched; asked %q", searched.asked)
			}
			if got := ids(res.Snippets); !reflect.DeepEqual(got, []string{"1", "2"}) {
				t.Errorf("results = %v, want the usual search's", got)
			}
			if len(model.steps) != 1 {
				t.Errorf("after a failed first step the model shouldn't be asked again: %q", model.steps)
			}
			untouched(t, res.Snippets, rep)
		})
	}
}

func TestNoServer(t *testing.T) {
	m, _ := localmodel.New("http://127.0.0.1:1/v1", "x") // nothing listens on port 1
	searched := &fakeSearch{}
	res, rep := Run(context.Background(), m, fibInput(), searched.search, Options{Timeout: 5 * time.Second})
	if !strings.Contains(rep.Fallback, "couldn't reach") || len(res.Snippets) != 2 {
		t.Errorf("fallback %q, %d results", rep.Fallback, len(res.Snippets))
	}
}

func TestBadRankingKeepsTheUsualOrder(t *testing.T) {
	cases := map[string]*fakeModel{
		"twice":        {ranking: `{"order":[0,0],"why":[]}`},
		"out of range": {ranking: `{"order":[9],"why":[]}`},
		"negative":     {ranking: `{"order":[-1],"why":[]}`},
		"string order": {ranking: `{"order":"3,0","why":[]}`},
		"prose":        {ranking: `The best one is number 3.`},
		"timeout":      {ranking: `{"order":[3],"why":[]}`, slow: "ranking", delay: 2 * time.Second},
	}
	for name, model := range cases {
		t.Run(name, func(t *testing.T) {
			model.plan = goodPlan
			m := model.start(t)
			searched := &fakeSearch{}
			res, rep := Run(context.Background(), m, fibInput(), searched.search, Options{Timeout: 100 * time.Millisecond})
			if got := ids(res.Snippets); !reflect.DeepEqual(got, []string{"3", "1", "2", "4"}) {
				t.Errorf("order = %v, want the usual one", got)
			}
			if rep.Reranked || !strings.Contains(rep.Fallback, "reorder") || rep.Notes != nil {
				t.Errorf("report = %+v", rep)
			}
			if rep.Summary == "" || len(rep.Searched) != 3 {
				t.Errorf("the first step's work should stay: %+v", rep)
			}
			untouched(t, res.Snippets, rep)
		})
	}
}

func TestGuard(t *testing.T) {
	code := `import pandas as pd
from functools import lru_cache
from billing.models import InvoiceRecord

DB = "postgres://reports.acme-corp.internal:5432/ledger"
MAX_RETRIES = 8675309

def compute_invoice_totals(rows):
    # see ticket ZX-4411 from Contoso
    df = pd.DataFrame(rows)
    result = df.groupby("customer").sum()
    return result
`
	py, _ := lang.Lookup("python")
	in := Input{Question: "my compute_invoice_totals is slow, speed up groupby", Lang: py, Code: code, Context: codectx.Read(code, 11, "python")}
	keep := []string{
		"pandas groupby sum faster",               // library and question words
		"python lru_cache recursion",              // a name from the standard library
		"compute invoice totals python speed",     // the question named it
		"pandas aggregate rows by column quickly", // general words that the code also uses ("rows", "result")
		"python dataframe sum results",            // plural of a general word
		"c++ std::vector reserve",                 // other languages' punctuation is fine
	}
	drop := map[string]string{
		"pandas acme corp report":                                 `"acme"`,
		"postgres ledger connection python":                       `"postgres"`,
		"pandas groupby customer":                                 `"customer"`,
		"InvoiceRecord pandas sum":                                `"invoicerecord"`,
		"contoso ticket workflow":                                 `"contoso"`,
		"pandas retries 8675309":                                  "8675309",
		"df.groupby(\"customer\").sum() slow":                     "looks like code",
		"pandas sum where x = 1":                                  "looks like code",
		"one two three four five six seven eight nine ten eleven": "too long",
		strings.Repeat("pandas ", 13):                             "too long",
	}
	var phrasings []string
	phrasings = append(phrasings, keep...)
	for p := range drop {
		phrasings = append(phrasings, p)
	}
	phrasings = append(phrasings, "Speed up groupby, my compute_invoice_totals is slow") // the question again
	kept, dropped := Guard(phrasings, in)
	if !reflect.DeepEqual(kept, keep) {
		t.Errorf("kept %q\nwant %q", kept, keep)
	}
	reasons := map[string]string{}
	for _, d := range dropped {
		reasons[strings.TrimSpace(d.Phrasing)] = d.Reason
	}
	for p, why := range drop {
		if r, ok := reasons[strings.TrimSpace(p)]; !ok || !strings.Contains(r, why) {
			t.Errorf("%q: dropped %v for %q, want a reason with %s", p, ok, r, why)
		}
	}
	if len(dropped) != len(drop) {
		t.Errorf("dropped %d, want %d: %+v", len(dropped), len(drop), dropped)
	}
}

// What the code takes from the standard library is public: json.Unmarshal's
// "unmarshal" may be searched for. The user's own ZephyrConfig may not, nor
// what it reaches through its own package, ledger.Nebulize.
func TestGuardAllowsALibrarysOwnNames(t *testing.T) {
	code := `package config

import (
	"encoding/json"
	"os"

	"example.com/acme/ledger"
)

type ZephyrConfig struct{ Port int }

func load(path string) (*ZephyrConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c ZephyrConfig
	err = json.Unmarshal(data, &c)
	ledger.Nebulize(&c)
	return &c, err
}

func (c *ZephyrConfig) quasarPort() int { return c.Port }
`
	golang, _ := lang.Lookup("go")
	in := Input{Question: "how do I reject unknown fields", Lang: golang, Code: code, Context: codectx.Read(code, 17, "go")}
	kept, dropped := Guard([]string{
		"go unmarshal json unknown fields",
		"go readfile json",
		"go zephyr config unknown fields",
		"go quasar port",
		"go ledger nebulize",
	}, in)
	want := []string{"go unmarshal json unknown fields", "go readfile json"}
	if !reflect.DeepEqual(kept, want) {
		t.Errorf("kept %q, want %q (dropped %+v)", kept, want, dropped)
	}
	if len(dropped) != 3 || !strings.Contains(dropped[0].Reason, `"zephyr"`) || !strings.Contains(dropped[1].Reason, `"quasar"`) || !strings.Contains(dropped[2].Reason, `"nebulize"`) {
		t.Errorf("dropped %+v", dropped)
	}
	if got := stdMembers("x := os.path.join(a, b)", []string{"os", "path"}); !reflect.DeepEqual(got, []string{"path", "join"}) {
		t.Errorf("stdMembers = %q", got)
	}
}

func TestExcerptIsBounded(t *testing.T) {
	var b strings.Builder
	b.WriteString("import os\nfrom collections import Counter\n\n")
	for i := 4; i < 3000; i++ {
		switch i {
		case 2000:
			b.WriteString("def count_words(text):\n")
		case 2030:
			b.WriteString("    # cursor\n")
		case 2900:
			b.WriteString("FAR_AWAY_SECRET = 'hunter2'\n")
		default:
			fmt.Fprintf(&b, "    x%d = %d\n", i, i)
		}
	}
	code := b.String()
	ex := Excerpt(code, 2030, excerptChars)
	if len(ex) > excerptChars {
		t.Errorf("excerpt is %d characters, over %d", len(ex), excerptChars)
	}
	for _, want := range []string{"  import os", "  from collections import Counter", "  def count_words(text):", "→     # cursor"} {
		if !strings.Contains(ex, want) {
			t.Errorf("excerpt lacks %q:\n%s", want, ex)
		}
	}
	if strings.Contains(ex, "FAR_AWAY_SECRET") || strings.Contains(ex, "x100 ") {
		t.Errorf("excerpt has lines far from the cursor:\n%s", ex)
	}
	if short := Excerpt(code, 2030, 300); len(short) > 300 || !strings.Contains(short, "→     # cursor") {
		t.Errorf("a small budget keeps the cursor line:\n%s", short)
	}
	if Excerpt("  \n", 1, 100) != "" {
		t.Error("no code, no excerpt")
	}

	// What reaches the model is that excerpt, not the file.
	model := &fakeModel{plan: `{"summary":"x","queries":[],"constraints":[]}`, ranking: `{"order":[],"why":[]}`}
	m := model.start(t)
	py, _ := lang.Lookup("python")
	Run(context.Background(), m, Input{Question: "count words", Lang: py, Code: code, Cursor: 2030}, (&fakeSearch{}).search, Options{})
	for _, p := range model.prompts {
		if strings.Contains(p, "FAR_AWAY_SECRET") || len(p) > excerptChars+3000 {
			t.Errorf("the model was sent %d characters, or code far from the cursor", len(p))
		}
	}
}

func TestParseRankingNotes(t *testing.T) {
	order, why, err := ParseRanking(`{"order":[2,0,1],"why":["a\n\nb", "`+strings.Repeat("x", 300)+`"]}`, 3)
	if err != nil || !reflect.DeepEqual(order, []int{2, 0, 1}) {
		t.Fatalf("order %v, err %v", order, err)
	}
	if why[0] != "a b" || len([]rune(why[1])) != 140 {
		t.Errorf("notes are one short line: %q", why)
	}
}
