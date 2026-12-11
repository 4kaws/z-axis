package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"zaxis/internal/codectx"
	"zaxis/internal/engine"
	"zaxis/internal/httpcache"
	"zaxis/internal/lang"
	"zaxis/internal/localmodel"
	"zaxis/internal/snippet"
	"zaxis/internal/source"
	"zaxis/internal/source/stackoverflow"
	"zaxis/internal/stuck"
)

// replayModel answers the model's first step with what the model said in
// an earlier run, so the searches are the same ones and come from the
// cache; the real model does the ranking.
type replayModel struct {
	real *localmodel.Client
	plan string
}

func (m *replayModel) JSON(ctx context.Context, name string, schema map[string]any, msgs []localmodel.Message, maxTokens int) (string, error) {
	if name == "situation" {
		return m.plan, nil
	}
	return m.real.JSON(ctx, name, schema, msgs, maxTokens)
}

type replayed struct {
	Case     string   `json:"case"`
	Hit1     bool     `json:"hit1"`
	Hit3     bool     `json:"hit3"`
	Found    bool     `json:"found"`
	Rank     int      `json:"rank"`     // of the first fitting snippet, from 1; 0 if none
	PoolRank int      `json:"poolRank"` // its place before the model ranked, from 1
	K        int      `json:"k"`
	Cause    string   `json:"cause"` // for a miss of the first 3
	Finders  []string `json:"finders"`
	Top      []string `json:"top"`
	RerankMS int64    `json:"rerankMs"`
	Errors   []string `json:"errors,omitempty"`
}

// replay runs "I'm stuck here" in this process on the cases of an earlier
// run (its -out file): same searches, from the cache, so no Stack Exchange
// quota; the model ranks live. It says, for each case that misses the
// first 3, why: no search found a fitting snippet ("not found"), one did
// but it wasn't among those the model ranks ("pool"), or the model ranked
// it low ("ranking").
func replay(picked []evalCase, from, url, name string, k int, out string) {
	data, err := os.ReadFile(from)
	if err != nil {
		fmt.Fprintln(os.Stderr, "stuckeval:", err)
		os.Exit(2)
	}
	var before []result
	if err := json.Unmarshal(data, &before); err != nil {
		fmt.Fprintln(os.Stderr, "stuckeval:", err)
		os.Exit(2)
	}
	plans := map[string]*report{}
	for _, r := range before {
		for _, x := range r.Runs {
			if x.Mode == "stuck" && x.Stuck != nil && !x.Quota {
				plans[r.Case] = x.Stuck
			}
		}
	}
	m, err := localmodel.New(url, name)
	if err != nil {
		fmt.Fprintln(os.Stderr, "stuckeval:", err)
		os.Exit(2)
	}
	client := &httpcache.Client{HTTP: &http.Client{Timeout: 20 * time.Second}, TTL: 7 * 24 * time.Hour, UserAgent: "zaxis/stuckeval"}
	if dir, err := os.UserCacheDir(); err == nil {
		client.Dir = filepath.Join(dir, "zaxis", "http")
	}
	eng := &engine.Engine{Sources: []source.Source{&stackoverflow.Source{Client: client, Key: os.Getenv("ZAXIS_STACKEXCHANGE_KEY")}}, Timeout: 15 * time.Second}

	var all []replayed
	for _, c := range picked {
		rep := plans[c.Name]
		if rep == nil {
			continue
		}
		code, cursor := cursorOf(c.Code)
		l, _ := lang.Lookup(c.Lang)
		in := stuck.Input{Question: c.Question, Lang: l, Code: code, Cursor: cursor, Context: codectx.Read(code, cursor, l.ID)}
		queries := append([]string{}, rep.Searched[1:]...)
		for _, d := range rep.Dropped {
			queries = append(queries, d.Phrasing)
		}
		plan, _ := json.Marshal(map[string]any{"summary": rep.Summary, "queries": queries, "constraints": orEmpty(rep.Constraints)})
		good := regexp.MustCompile(c.Good)
		r := replayed{Case: c.Name}

		var mu sync.Mutex
		search := func(ctx context.Context, q source.Query, i int) engine.Result {
			res := eng.Search(ctx, q, engine.Options{})
			mu.Lock()
			defer mu.Unlock()
			for _, e := range res.Errors {
				r.Errors = append(r.Errors, e.Source+": "+e.Error)
			}
			for _, s := range res.Snippets {
				if fits(good, s) {
					r.Finders = append(r.Finders, q.Text)
					break
				}
			}
			return res
		}
		trace := func(merged []snippet.Snippet, k int) {
			r.K = k
			for i, s := range merged {
				if fits(good, s) {
					r.PoolRank = i + 1
					return
				}
			}
		}
		res, sr := stuck.Run(context.Background(), &replayModel{real: m, plan: string(plan)}, in, search,
			stuck.Options{Model: name, Limit: 20, Rerank: k, Trace: trace})
		r.RerankMS = sr.Timings.RerankMS
		if sr.Fallback != "" {
			r.Errors = append(r.Errors, "fallback: "+sr.Fallback)
		}
		for i, s := range res.Snippets {
			ok := fits(good, s)
			if ok && r.Rank == 0 {
				r.Rank = i + 1
			}
			if i < 3 {
				mark := " "
				if ok {
					mark = "✓"
				}
				r.Top = append(r.Top, fmt.Sprintf("%s %s <%s>", mark, s.Title, s.URL))
			}
		}
		r.Found, r.Hit3, r.Hit1 = r.Rank > 0, r.Rank > 0 && r.Rank <= 3, r.Rank == 1
		switch {
		case r.Hit3:
		case r.PoolRank == 0:
			r.Cause = "not found"
		case r.PoolRank > r.K:
			r.Cause = "pool"
		default:
			r.Cause = "ranking"
		}
		all = append(all, r)
		fmt.Printf("%-26s rank %2d (before ranking %2d of k=%d)  %-9s rerank %5d ms  found by: %s\n", r.Case, r.Rank, r.PoolRank, r.K, r.Cause, r.RerankMS, strings.Join(r.Finders, " | "))
		for _, t := range r.Top {
			fmt.Printf("    %s\n", t)
		}
		for _, e := range r.Errors {
			fmt.Printf("    ! %s\n", e)
		}
	}

	var n, h1, h3, found, p1, p3 int
	causes := map[string]int{}
	var ms []int64
	for _, r := range all {
		if len(r.Errors) > 0 {
			continue
		}
		n++
		h1 += b2i(r.Hit1)
		h3 += b2i(r.Hit3)
		found += b2i(r.Found)
		causes[r.Cause]++
		p1 += b2i(r.PoolRank == 1)
		p3 += b2i(r.PoolRank > 0 && r.PoolRank <= 3)
		ms = append(ms, r.RerankMS)
	}
	fmt.Printf("\nreplayed %d cases: hit@1 %d, hit@3 %d, found %d (before the model ranks: hit@1 %d, hit@3 %d); misses: not found %d, pool %d, ranking %d; rerank median %s\n",
		n, h1, h3, found, p1, p3, causes["not found"], causes["pool"], causes["ranking"], secs(quantile(ms, 0.5)))
	if out != "" {
		data, _ := json.MarshalIndent(all, "", "  ")
		if err := os.WriteFile(out, data, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "stuckeval:", err)
		}
	}
}

func fits(good *regexp.Regexp, s snippet.Snippet) bool {
	code := s.Paste
	if code == "" {
		code = s.Code
	}
	return good.MatchString(code)
}

func orEmpty(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}
