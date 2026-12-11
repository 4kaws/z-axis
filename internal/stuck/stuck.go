// Package stuck is Z-Axis's optional "I'm stuck here" mode. A model running
// on the user's own computer reads the code written so far and the
// question ("I'm stuck making my Fibonacci fast"), works out which step is
// missing, suggests a few search phrasings, and then reorders the snippets
// the usual sources found by how well they fit that code.
//
// The model never writes, edits or adapts code. Snippets stay exactly as
// their authors published them, with their source, author and license; the
// model's words (its summary of the situation and a short note on why a
// snippet fits) travel apart from them, in Report, and are shown as the
// model's. Search phrasings are checked before they leave the computer: one
// that borrows a name or a string from the code is dropped (see Guard).
// When the model is missing, slow or makes no sense, the result is the
// usual search, fitted to the file without AI.
package stuck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"

	"zaxis/internal/codectx"
	"zaxis/internal/engine"
	"zaxis/internal/lang"
	"zaxis/internal/localmodel"
	"zaxis/internal/query"
	"zaxis/internal/snippet"
	"zaxis/internal/source"
)

// Model is a chat model that replies in JSON; *localmodel.Client is one.
type Model interface {
	JSON(ctx context.Context, name string, schema map[string]any, msgs []localmodel.Message, maxTokens int) (string, error)
}

// Input is what the model reads.
type Input struct {
	Question string
	Lang     lang.Lang
	Code     string          // the file being edited; may be empty
	Cursor   int             // the cursor's line, from 1; 0 if unknown
	Context  codectx.Context // what codectx read from Code
}

// Plan is the model's reading of the situation.
type Plan struct {
	Summary     string   // one line: what's done, and which step is asked about
	Queries     []string // up to 3 search phrasings, not yet checked by Guard
	Constraints []string // what a fitting snippet should respect: "keep it recursive"
}

// Dropped is a search phrasing the privacy guard kept on the computer.
type Dropped struct {
	Phrasing string `json:"phrasing"`
	Reason   string `json:"reason"`
}

// Timings are how long each step took, in milliseconds.
type Timings struct {
	AnalyzeMS int64 `json:"analyze_ms"`
	SearchMS  int64 `json:"search_ms"`
	RerankMS  int64 `json:"rerank_ms"`
}

// Report is what the model added, printed as "stuck" in zaxis's JSON. None
// of it is ever part of a snippet: editors show it as the model's words.
type Report struct {
	Model       string            `json:"model"`
	Summary     string            `json:"summary,omitempty"`
	Constraints []string          `json:"constraints,omitempty"`
	Searched    []string          `json:"searched"`          // what went to the sources: the question first
	Dropped     []Dropped         `json:"dropped,omitempty"` // phrasings that stayed on the computer
	Reranked    bool              `json:"reranked"`
	Notes       map[string]string `json:"notes,omitempty"`    // snippet id → the model's note on why it fits
	Fallback    string            `json:"fallback,omitempty"` // what went wrong, when something did
	Timings     Timings           `json:"timings"`
}

// Searcher runs the usual search for one phrasing; i is its position, 0
// for the question as typed. It returns every snippet found, unlimited.
type Searcher func(ctx context.Context, q source.Query, i int) engine.Result

// Options tune a run.
type Options struct {
	Model   string        // the model's name, for the report
	Timeout time.Duration // for each model call (default 20s)
	Limit   int           // most snippets in the result; 0 means all
	Rerank  int           // how many of the best results the model reorders (default 10)

	// Trace, for evaluations, sees every merged result in order just
	// before the model ranks the first k.
	Trace func(merged []snippet.Snippet, k int)
}

const (
	maxPhrase      = 80   // characters in a search phrasing
	maxPhraseWords = 10   // words in a search phrasing
	excerptChars   = 4000 // of code the model reads to understand the situation
	rerankCode     = 1800 // of code it reads again while ranking
	snippetChars   = 500  // of each snippet's code shown for ranking
	snippetLines   = 14
)

// Run reads the situation with the model, searches with the question and
// the model's phrasings that pass Guard, and lets the model reorder the
// best results. If the model fails at the first step, it returns the usual
// search for the question; if it fails at the last, the usual order.
func Run(ctx context.Context, m Model, in Input, search Searcher, opts Options) (engine.Result, Report) {
	if opts.Timeout <= 0 {
		opts.Timeout = 20 * time.Second
	}
	if opts.Rerank <= 0 {
		opts.Rerank = 10
	}
	rep := Report{Model: opts.Model, Searched: []string{in.Question}}
	base := source.Query{Text: in.Question, Keywords: query.Keywords(in.Question, in.Lang.Words()), Lang: in.Lang, Context: in.Context}

	start := time.Now()
	actx, cancel := context.WithTimeout(ctx, opts.Timeout)
	plan, err := Analyze(actx, m, in)
	cancel()
	rep.Timings.AnalyzeMS = time.Since(start).Milliseconds()
	if err != nil {
		rep.Fallback = fmt.Sprintf("The local model couldn't help (%s), so these are the usual results, fitted to your file without AI.", reason(err))
		start = time.Now()
		res := search(ctx, base, 0)
		rep.Timings.SearchMS = time.Since(start).Milliseconds()
		return limit(res, opts.Limit), rep
	}
	rep.Summary, rep.Constraints = plan.Summary, plan.Constraints

	kept, dropped := Guard(plan.Queries, in)
	rep.Dropped = dropped
	queries := []source.Query{base}
	for _, p := range kept {
		queries = append(queries, source.Query{Text: p, Keywords: query.Keywords(p, in.Lang.Words()), Lang: in.Lang, Context: in.Context})
		rep.Searched = append(rep.Searched, p)
	}

	start = time.Now()
	results := make([]engine.Result, len(queries))
	done := make(chan struct{})
	for i, q := range queries {
		go func() {
			results[i] = search(ctx, q, i)
			done <- struct{}{}
		}()
	}
	for range queries {
		<-done
	}
	res := merge(results)
	rep.Timings.SearchMS = time.Since(start).Milliseconds()

	if len(res.Snippets) > 1 {
		start = time.Now()
		k := min(opts.Rerank, len(res.Snippets))
		res.Snippets = withUsual(res.Snippets, results[0].Snippets, usualKept, k)
		if opts.Trace != nil {
			opts.Trace(res.Snippets, k)
		}
		rctx, cancel := context.WithTimeout(ctx, opts.Timeout)
		order, why, err := Rerank(rctx, m, in, plan, res.Snippets[:k])
		cancel()
		rep.Timings.RerankMS = time.Since(start).Milliseconds()
		if err != nil {
			rep.Fallback = fmt.Sprintf("The local model couldn't reorder the results (%s), so they're in the usual order.", reason(err))
		} else {
			rep.Reranked = true
			for j, note := range why {
				if j < len(order) && note != "" {
					if rep.Notes == nil {
						rep.Notes = map[string]string{}
					}
					rep.Notes[res.Snippets[order[j]].ID] = note
				}
			}
			res.Snippets = reorder(res.Snippets, k, fuse(order, k))
		}
	}
	return limit(res, opts.Limit), rep
}

func limit(res engine.Result, n int) engine.Result {
	if n > 0 && len(res.Snippets) > n {
		res.Snippets = res.Snippets[:n]
	}
	return res
}

// reason is an error as a short clause for the fallback message.
func reason(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "it took too long"
	}
	return oneLine(err.Error(), 160)
}

// merge joins the results of several phrasings: a snippet found twice keeps
// its best score, copies of the same code collapse into one, and the best
// come first.
func merge(results []engine.Result) engine.Result {
	out := results[0]
	var all []snippet.Snippet
	byID := map[string]int{}
	seenErr := map[string]bool{}
	out.Errors = nil
	for _, r := range results {
		for _, s := range r.Snippets {
			if j, ok := byID[s.ID]; ok {
				if s.Score > all[j].Score {
					all[j] = s
				}
				continue
			}
			byID[s.ID] = len(all)
			all = append(all, s)
		}
		for _, e := range r.Errors {
			if key := e.Source + "\x00" + e.Error; !seenErr[key] {
				seenErr[key] = true
				out.Errors = append(out.Errors, e)
			}
		}
	}
	all = engine.Dedupe(all)
	sort.SliceStable(all, func(i, j int) bool { return all[i].Score > all[j].Score })
	if all == nil {
		all = []snippet.Snippet{}
	}
	out.Snippets = all
	return out
}

// usualKept is how many of the usual search's first results the model
// always gets to rank.
const usualKept = 3

// withUsual moves the first n results of the usual search (the question
// alone) into the first k, the ones the model ranks, keeping the order
// otherwise. The model's searches can find better code, and when it
// misreads the code they find worse; either way the snippets a plain
// search would have shown first stay in reach.
func withUsual(snips, usual []snippet.Snippet, n, k int) []snippet.Snippet {
	want := map[string]bool{}
	for _, s := range usual[:min(n, len(usual))] {
		want[s.ID] = true
	}
	room := k
	for _, s := range snips {
		if want[s.ID] {
			room--
		}
	}
	out := make([]snippet.Snippet, 0, len(snips))
	var rest []snippet.Snippet
	for _, s := range snips {
		switch {
		case want[s.ID]:
			out = append(out, s)
		case room > 0:
			out = append(out, s)
			room--
		default:
			rest = append(rest, s)
		}
	}
	return append(out, rest...)
}

// reorder puts the first k snippets in the model's order: its picks first,
// then the ones it left out in their usual order, then everything after k.
func reorder(snips []snippet.Snippet, k int, order []int) []snippet.Snippet {
	out := make([]snippet.Snippet, 0, len(snips))
	picked := make([]bool, k)
	for _, i := range order {
		out = append(out, snips[i])
		picked[i] = true
	}
	for i := 0; i < k; i++ {
		if !picked[i] {
			out = append(out, snips[i])
		}
	}
	return append(out, snips[k:]...)
}

// The model's first step ---------------------------------------------------

const system = `You help a programmer who is stuck. You read the code they have written so far and their question, and work out what is already done and which step is missing. You never write, fix or complete code yourself: you only describe the situation, and later you rank code that other people published. Reply with JSON only.`

var planSchema = map[string]any{
	"type":                 "object",
	"additionalProperties": false,
	"required":             []string{"summary", "queries", "constraints"},
	"properties": map[string]any{
		"summary":     map[string]any{"type": "string"},
		"queries":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 3},
		"constraints": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 4},
	},
}

// Analyze asks the model what the code does so far, which step the
// question is about, how to search for it, and what a fitting answer must
// respect. Its reply must be exactly the JSON asked for.
func Analyze(ctx context.Context, m Model, in Input) (Plan, error) {
	var b strings.Builder
	describe(&b, in)
	if code := Excerpt(in.Code, in.Cursor, excerptChars); code != "" {
		fmt.Fprintf(&b, "Their code (the line marked → is where the cursor is):\n%s\n\n", code)
	} else {
		b.WriteString("They have no code open.\n\n")
	}
	fmt.Fprintf(&b, "Their question: %s\n\n", in.Question)
	b.WriteString(`Reply with a JSON object:
- "summary": one line of at most 20 words: what this code does so far, then which step their question is about.
- "queries": 1 to 3 web search phrasings that would find code for that missing step, 3 to 8 words each, the most useful first. Each names the language, a library if the step needs one, and what the step must do, in plain words about this code and this question. They are sent to public search engines, so use only general programming words, the language and library names: never a function, variable, class, file or string name from this code, and never code.
- "constraints": up to 4 short things a fitting answer must respect, read from the code: the language version, libraries already in use, choices the code has already made. An empty list if there are none.`)

	reply, err := m.JSON(ctx, "situation", planSchema, []localmodel.Message{
		{Role: "system", Content: system},
		{Role: "user", Content: b.String()},
	}, 400)
	if err != nil {
		return Plan{}, err
	}
	return ParsePlan(reply)
}

func describe(b *strings.Builder, in Input) {
	if in.Lang.ID != "" {
		fmt.Fprintf(b, "Language: %s\n", in.Lang.ID)
	}
	var libs []string
	for _, l := range in.Context.Libraries {
		libs = append(libs, l.Name)
	}
	if len(libs) > 0 {
		fmt.Fprintf(b, "Libraries the file imports: %s\n", strings.Join(libs, ", "))
	}
	if in.Context.Function != "" {
		fmt.Fprintf(b, "The cursor is in: %s\n", in.Context.Function)
	}
	b.WriteString("\n")
}

// ParsePlan reads the model's first reply strictly: one JSON object with
// exactly the fields asked for, of the right types and sizes, and nothing
// after it. Only "constraints" may be missing.
func ParsePlan(reply string) (Plan, error) {
	var raw struct {
		Summary     *string   `json:"summary"`
		Queries     *[]string `json:"queries"`
		Constraints *[]string `json:"constraints"`
	}
	if err := decodeStrict(reply, &raw); err != nil {
		return Plan{}, err
	}
	if raw.Summary == nil || raw.Queries == nil {
		return Plan{}, errors.New("its reply left out the summary or the search phrasings")
	}
	var p Plan
	p.Summary = oneLine(*raw.Summary, 1000)
	switch {
	case p.Summary == "":
		return Plan{}, errors.New("its summary was empty")
	case len([]rune(p.Summary)) > 300:
		return Plan{}, errors.New("its summary was far longer than one line")
	case len(*raw.Queries) > 3:
		return Plan{}, fmt.Errorf("it suggested %d search phrasings, not at most 3", len(*raw.Queries))
	}
	for _, q := range *raw.Queries {
		if q = oneLine(q, 1000); q != "" {
			p.Queries = append(p.Queries, q)
		}
	}
	if raw.Constraints != nil {
		if len(*raw.Constraints) > 6 {
			return Plan{}, fmt.Errorf("it listed %d constraints, not a few", len(*raw.Constraints))
		}
		for _, c := range *raw.Constraints {
			if c = oneLine(c, 80); c != "" {
				p.Constraints = append(p.Constraints, c)
			}
		}
	}
	return p, nil
}

// decodeStrict decodes exactly one JSON object with no unknown fields.
func decodeStrict(reply string, v any) error {
	reply = strings.TrimSpace(reply)
	if !strings.HasPrefix(reply, "{") {
		return errors.New("its reply wasn't JSON")
	}
	dec := json.NewDecoder(strings.NewReader(reply))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("its reply wasn't the JSON asked for: %s", oneLine(err.Error(), 100))
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("its reply had more after the JSON")
	}
	return nil
}

// The privacy guard ------------------------------------------------------

var (
	identifierRe = regexp.MustCompile(`[A-Za-z_$][A-Za-z0-9_$]*`)
	numberRe     = regexp.MustCompile(`\d{3,}`)
	inWordQuote  = regexp.MustCompile(`(\pL)['’](\pL)`)
	memberRe     = regexp.MustCompile(`([A-Za-z_$][A-Za-z0-9_$]*)\s*(?:\.|::)\s*([A-Za-z_$][A-Za-z0-9_$]*)`)
)

// Guard decides which of the model's phrasings may go to search engines.
// It drops one that looks like code, is too long, repeats the question, or
// uses a word that comes from the code and from nowhere public: a name or
// a word of a string or comment in the file (whole, or a part of a
// camelCase or snake_case name), or a number of 3 or more digits from it.
// Words are fine when they're also in the question, are the language's or
// an imported library's names, are what the code uses from the standard
// library (Unmarshal in json.Unmarshal), or are general programming or
// English words.
func Guard(phrasings []string, in Input) (kept []string, dropped []Dropped) {
	private := codeWords(in.Code)
	allowed := map[string]bool{}
	allow := func(words ...string) {
		for _, w := range words {
			w = strings.ToLower(w)
			allowed[w] = true
			for _, part := range query.Words(w) {
				allowed[part] = true
			}
		}
	}
	allow(strings.Fields(in.Question)...)
	for _, id := range identifierRe.FindAllString(in.Question, -1) {
		allow(id)
	}
	allow(in.Lang.Words()...)
	allow(in.Lang.ID, in.Lang.Tag, in.Lang.GitHub)
	allow(codectx.Imported(in.Code, in.Lang.ID)...)
	allow(stdMembers(in.Code, codectx.Std(in.Code, in.Lang.ID))...)
	for _, l := range in.Context.Libraries {
		allow(l.Name, l.Tag)
	}

	seen := map[string]bool{key(in.Question, in.Lang): true}
	for _, p := range phrasings {
		p = oneLine(p, 1000)
		if p == "" {
			continue
		}
		if r := checkPhrase(p, private, allowed); r != "" {
			dropped = append(dropped, Dropped{Phrasing: p, Reason: r})
			continue
		}
		if k := key(p, in.Lang); seen[k] {
			continue // the same search again
		} else {
			seen[k] = true
		}
		kept = append(kept, p)
	}
	return kept, dropped
}

// stdMembers finds the names the code reaches through a standard-library
// module, like Unmarshal in json.Unmarshal: they're the library's, not the
// user's. Members of other modules aren't public: the module could be the
// project's own.
func stdMembers(code string, std []string) []string {
	lib := map[string]bool{}
	for _, name := range std {
		lib[strings.ToLower(name)] = true
	}
	var out []string
	for i := 0; i < len(code); {
		m := memberRe.FindStringSubmatchIndex(code[i:])
		if m == nil {
			break
		}
		if lib[strings.ToLower(code[i+m[2]:i+m[3]])] {
			out = append(out, code[i+m[4]:i+m[5]])
		}
		i += m[3] // the member may qualify the next one, as in std::fs::read
	}
	return out
}

func key(phrase string, l lang.Lang) string {
	words := query.Keywords(phrase, l.Words())
	sort.Strings(words)
	return strings.Join(words, " ")
}

// checkPhrase says why p must stay on the computer, or "".
func checkPhrase(p string, private, allowed map[string]bool) string {
	if len([]rune(p)) > maxPhrase || len(strings.Fields(p)) > maxPhraseWords {
		return "too long for a search"
	}
	if strings.ContainsAny(inWordQuote.ReplaceAllString(p, "$1$2"), "(){}[];=\"'`\\|$\n") {
		return "looks like code"
	}
	for _, field := range strings.Fields(p) {
		field = strings.ToLower(strings.Trim(field, `.,:;!?`))
		for _, n := range numberRe.FindAllString(field, -1) {
			if private[n] && !allowed[n] {
				return fmt.Sprintf("has the number %s from your code", n)
			}
		}
		candidates := append([]string{field}, identifierRe.FindAllString(field, -1)...)
		for _, id := range identifierRe.FindAllString(field, -1) {
			candidates = append(candidates, query.Words(id)...)
		}
		for _, c := range candidates {
			c = strings.ToLower(c)
			if len(c) <= 2 || !private[c] || allowed[c] || isGeneral(c) {
				continue
			}
			return fmt.Sprintf("uses %q from your code", c)
		}
	}
	return ""
}

// isGeneral reports whether w, or its singular, is a general word.
func isGeneral(w string) bool {
	switch {
	case general[w]:
		return true
	case strings.HasSuffix(w, "ies") && general[strings.TrimSuffix(w, "ies")+"y"]:
		return true
	case strings.HasSuffix(w, "es") && general[strings.TrimSuffix(w, "es")]:
		return true
	case strings.HasSuffix(w, "s") && general[strings.TrimSuffix(w, "s")]:
		return true
	}
	return false
}

// codeWords is every word of the code, lowercased: names whole and in
// their camelCase and snake_case parts, the words of strings and comments,
// and numbers of 3 or more digits.
func codeWords(code string) map[string]bool {
	words := map[string]bool{}
	for _, id := range identifierRe.FindAllString(code, -1) {
		words[strings.ToLower(id)] = true
		for _, part := range query.Words(id) {
			words[part] = true
		}
	}
	for _, n := range numberRe.FindAllString(code, -1) {
		words[n] = true
	}
	return words
}

// The model's second step ------------------------------------------------

var rerankSchema = map[string]any{
	"type":                 "object",
	"additionalProperties": false,
	"required":             []string{"order", "why"},
	"properties": map[string]any{
		"order": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
		"why":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 3},
	},
}

// Rerank asks the model which snippets fit the code and its constraints
// best. It answers with snippet numbers only, best first, and a short note
// for each of the first few; it never sees a way to change a snippet.
func Rerank(ctx context.Context, m Model, in Input, plan Plan, snips []snippet.Snippet) ([]int, []string, error) {
	var b strings.Builder
	describe(&b, in)
	fmt.Fprintf(&b, "The situation: %s\n", plan.Summary)
	if len(plan.Constraints) > 0 {
		fmt.Fprintf(&b, "A fitting answer must respect: %s\n", strings.Join(plan.Constraints, "; "))
	}
	fmt.Fprintf(&b, "Their question: %s\n\n", in.Question)
	if code := Excerpt(in.Code, in.Cursor, rerankCode); code != "" {
		fmt.Fprintf(&b, "Their code (→ marks the cursor):\n%s\n\n", code)
	}
	fmt.Fprintf(&b, "Code that other people published, numbered 0 to %d:\n\n", len(snips)-1)
	for i, s := range snips {
		fmt.Fprintf(&b, "[%d] %s (%s)\n%s\n\n", i, oneLine(s.Title, 120), s.Source, head(pasteOf(s)))
	}
	b.WriteString(`Rank the published code by how well it fits this programmer's code and the constraints for the missing step, best first. Leave out any that would not help.
Reply with a JSON object:
- "order": the numbers of the useful ones, best first.
- "why": for each of the first 3 numbers in "order", one short line (at most 15 words) on why it fits their code. Never write code.`)

	reply, err := m.JSON(ctx, "ranking", rerankSchema, []localmodel.Message{
		{Role: "system", Content: system},
		{Role: "user", Content: b.String()},
	}, 300)
	if err != nil {
		return nil, nil, err
	}
	return ParseRanking(reply, len(snips))
}

// ParseRanking reads the model's ranking strictly: numbers from 0 to n-1,
// each at most once. Notes are made one line of at most 140 characters.
func ParseRanking(reply string, n int) ([]int, []string, error) {
	var raw struct {
		Order *[]int    `json:"order"`
		Why   *[]string `json:"why"`
	}
	if err := decodeStrict(reply, &raw); err != nil {
		return nil, nil, err
	}
	if raw.Order == nil {
		return nil, nil, errors.New("its reply left out the order")
	}
	seen := map[int]bool{}
	for _, i := range *raw.Order {
		if i < 0 || i >= n {
			return nil, nil, fmt.Errorf("it ranked snippet %d, but there are only %d", i, n)
		}
		if seen[i] {
			return nil, nil, fmt.Errorf("it ranked snippet %d twice", i)
		}
		seen[i] = true
	}
	var why []string
	if raw.Why != nil {
		if len(*raw.Why) > 10 {
			return nil, nil, errors.New("it wrote far more notes than asked")
		}
		for _, w := range *raw.Why {
			why = append(why, oneLine(w, 140))
		}
	}
	return *raw.Order, why, nil
}

// fuseC is reciprocal rank fusion's constant: small, as only the first
// few places matter.
const fuseC = 3

// fuse combines the model's order (the numbers it found useful, best
// first) with the searches' order of the first k, by reciprocal rank
// fusion with equal weights: each snippet scores 1/(c+place) in each
// order. One misjudgment of a small model can't bury what the searches
// put first: to move a snippet above another, the model must be surer
// than the searches were the other way. On a tie the searches' order
// stays.
func fuse(order []int, k int) []int {
	score := make([]float64, k)
	for i := range k {
		score[i] = 1 / (fuseC + float64(i+1))
	}
	for p, i := range order {
		score[i] += 1 / (fuseC + float64(p+1))
	}
	out := make([]int, k)
	for i := range out {
		out[i] = i
	}
	sort.SliceStable(out, func(a, b int) bool { return score[out[a]] > score[out[b]] })
	return out
}

func pasteOf(s snippet.Snippet) string {
	if s.Paste != "" {
		return s.Paste
	}
	return s.Code
}

// head is the start of a snippet's code, for the model to judge it by.
func head(code string) string {
	lines := strings.Split(code, "\n")
	cut := len(lines) > snippetLines
	if cut {
		lines = lines[:snippetLines]
	}
	out := strings.Join(lines, "\n")
	if r := []rune(out); len(r) > snippetChars {
		out, cut = string(r[:snippetChars]), true
	}
	if cut {
		out += "\n…"
	}
	return out
}

// The code the model reads -------------------------------------------------

var importLine = regexp.MustCompile(`^\s*(import\b|from\s+[\w.]+\s+import\b|using\s+[\w.]+\s*;|#\s*include\b|require\b|use\s+[\w:]+|extern\s+crate\b|package\s+\w|library\(|(const|let|var)\s+.*=\s*require\()`)

// Excerpt is the part of the file the model reads: the imports, the
// function the cursor is in, and some lines around the cursor, at most
// maxChars long (lines farthest from the cursor go first), with the
// cursor's line marked →. A large file is never sent whole.
func Excerpt(code string, cursor, maxChars int) string {
	if strings.TrimSpace(code) == "" {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(code, "\r\n", "\n"), "\n")
	for i, l := range lines {
		if r := []rune(l); len(r) > 200 {
			lines[i] = string(r[:200]) + "…"
		}
	}
	if cursor <= 0 || cursor > len(lines) {
		cursor = len(lines)
	}
	_, fstart := codectx.FunctionAt(code, cursor)
	from := max(1, cursor-30)
	if fstart > 0 && fstart < from {
		from = fstart
	}
	to := min(len(lines), cursor+12)

	var imports []string
	inGoBlock := false
	for i := 0; i < min(len(lines), 300) && len(imports) < 25; i++ {
		l := lines[i]
		t := strings.TrimSpace(l)
		take := inGoBlock || importLine.MatchString(l)
		if strings.HasPrefix(t, "import (") {
			inGoBlock = true
		} else if inGoBlock && t == ")" {
			inGoBlock = false
		}
		if take && i+1 < from {
			imports = append(imports, l)
		}
	}

	render := func() string {
		var b strings.Builder
		for _, l := range imports {
			b.WriteString("  " + l + "\n")
		}
		if from > 1 {
			b.WriteString("  …\n")
		}
		for n := from; n <= to; n++ {
			mark := "  "
			if n == cursor {
				mark = "→ "
			}
			b.WriteString(mark + lines[n-1] + "\n")
		}
		if to < len(lines) {
			b.WriteString("  …\n")
		}
		return strings.TrimRight(b.String(), "\n")
	}
	out := render()
	for len(out) > maxChars {
		switch {
		case to > cursor+4:
			to--
		case from < cursor-8:
			from++
		case len(imports) > 0:
			imports = imports[:len(imports)-1]
		case to > cursor:
			to--
		case from < cursor:
			from++
		default:
			if r := []rune(out); len(r) > maxChars {
				return string(r[:maxChars])
			}
			return out
		}
		out = render()
	}
	return out
}

// oneLine collapses whitespace and cuts s to at most n runes.
func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		s = string(r[:n-1]) + "…"
	}
	return s
}
