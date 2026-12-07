// Package engine asks every source at once, then merges, filters and ranks
// what they found. It never changes a snippet's code; for a console
// session it adds a pasteable copy next to it (see package console).
package engine

import (
	"context"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"zaxis/internal/codectx"
	"zaxis/internal/console"
	"zaxis/internal/license"
	"zaxis/internal/query"
	"zaxis/internal/snippet"
	"zaxis/internal/source"
)

type Engine struct {
	Sources []source.Source
	Timeout time.Duration // per search; zero means no limit
}

type Options struct {
	Limit   int // zero means no limit
	License license.Filter
}

type SourceError struct {
	Source string `json:"source"`
	Error  string `json:"error"`
}

// Result is what `zaxis search --json` prints.
type Result struct {
	Query    string            `json:"query"`
	Language string            `json:"language,omitempty"`
	Context  *codectx.Context  `json:"context,omitempty"` // what the code around the cursor added, if anything
	Snippets []snippet.Snippet `json:"snippets"`
	Errors   []SourceError     `json:"errors,omitempty"`
}

func (e *Engine) Search(ctx context.Context, q source.Query, opts Options) Result {
	if e.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, e.Timeout)
		defer cancel()
	}

	type found struct {
		snippets []snippet.Snippet
		err      error
	}
	results := make([]found, len(e.Sources))
	done := make(chan struct{})
	for i, s := range e.Sources {
		go func(i int, s source.Source) {
			sn, err := s.Search(ctx, q)
			results[i] = found{sn, err}
			done <- struct{}{}
		}(i, s)
	}
	for range e.Sources {
		<-done
	}

	res := Result{Query: q.Text, Language: q.Lang.ID, Snippets: []snippet.Snippet{}}
	if !q.Context.Empty() {
		res.Context = &q.Context
	}
	var all []snippet.Snippet
	for i, f := range results {
		if f.err != nil {
			res.Errors = append(res.Errors, SourceError{Source: e.Sources[i].Name(), Error: f.err.Error()})
		}
		for _, s := range f.snippets {
			s.Score = Score(s, q.Keywords) + ContextBoost(s, q.Context)
			all = append(all, s)
		}
	}

	// Filter before deduplicating, so a permissive copy of some code isn't
	// dropped in favour of a copy the filter then hides.
	var allowed []snippet.Snippet
	for _, s := range all {
		if opts.License.Allows(s.License) {
			allowed = append(allowed, s)
		}
	}
	for _, s := range Dedupe(allowed) {
		s.Attribution = s.Credit()
		s.CreditRequired = s.License.NeedsCredit()
		if s.Paste == "" {
			s.Paste = console.Paste(s.Code, q.Lang.ID)
		}
		res.Snippets = append(res.Snippets, s)
	}
	sort.SliceStable(res.Snippets, func(i, j int) bool { return res.Snippets[i].Score > res.Snippets[j].Score })
	if opts.Limit > 0 && len(res.Snippets) > opts.Limit {
		res.Snippets = res.Snippets[:opts.Limit]
	}
	return res
}

// votesWeight says how much a source's votes count. Stack Overflow votes
// are about the answer itself; GitHub stars are about the whole repository.
var votesWeight = map[string]float64{"stackoverflow": 0.5, "github": 0.15}

// Score ranks a snippet. How well its title matches the question matters
// most (a perfect match is worth 12), so a popular answer to a different
// question can't outrank the right one. Then come the source's own order,
// votes, accepted answers, the code itself mentioning the question's
// words, and small penalties for later blocks of the same answer and for
// code too long to read at a glance.
func Score(s snippet.Snippet, keywords []string) float64 {
	w, ok := votesWeight[s.Source]
	if !ok {
		w = 0.25
	}
	v := 12 * query.Match(keywords, s.Title)
	v += 2 / float64(1+s.Rank)
	v += w * math.Log1p(math.Max(0, float64(s.Votes)))
	if s.Accepted {
		v++
	}
	v += query.Match(keywords, s.Code)
	if s.Part > 1 {
		v -= float64(s.Part - 1)
	}
	if strings.Count(s.Code, "\n")+1 > 40 {
		v -= 1.5
	}
	return math.Round(v*100) / 100
}

// ContextBoost lifts snippets that fit the code around the cursor: about
// the library it uses (+3), or titled like the function the cursor is in
// (up to +2). Both stay well under a title match, so the question decides.
func ContextBoost(s snippet.Snippet, ctx codectx.Context) float64 {
	v := 0.0
	if lib := ctx.FocusLibrary(); lib != nil {
		names := append([]string{lib.Name}, lib.Aliases...)
		if slices.Contains(s.Tags, lib.Tag) || query.Match(names, s.Title) > 0 || usesAny(s.Code, names) {
			v += 3
		}
	}
	if len(ctx.Words) > 0 {
		v += 2 * query.Match(ctx.Words, s.Title)
	}
	return math.Round(v*100) / 100
}

func usesAny(code string, names []string) bool {
	for _, n := range names {
		if len(n) > 1 && (strings.Contains(code, n+".") || strings.Contains(code, n+"(") || strings.Contains(code, n+"::")) {
			return true
		}
	}
	return false
}

// Dedupe drops snippets whose code matches another's apart from whitespace,
// keeping the higher-scored one in the earlier one's place.
func Dedupe(in []snippet.Snippet) []snippet.Snippet {
	seen := map[string]int{}
	out := make([]snippet.Snippet, 0, len(in))
	for _, s := range in {
		key := strings.Join(strings.Fields(s.Code), " ")
		if j, ok := seen[key]; ok {
			if s.Score > out[j].Score {
				out[j] = s
			}
			continue
		}
		seen[key] = len(out)
		out = append(out, s)
	}
	return out
}
