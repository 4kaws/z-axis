// Command stuckeval compares, on cases where someone is stuck partway
// through their code, the top results of three ways to search: the plain
// search (the question only), the search fitted to the file without AI
// (--context), and "I'm stuck here" with a local model (--stuck).
//
//	go build -o bin/zaxis ./cmd/zaxis        (bin/zaxis.exe on Windows)
//	ollama pull gemma3:4b
//	go run ./scripts/stuckeval -model gemma3:4b -out stuckeval.json
//
// It runs the real zaxis program against Stack Overflow, so it needs the
// network and spends Stack Exchange quota: about 10 requests a case, 300 a
// day without a key. Answers are cached for 7 days, so a rerun (say with
// another model) mostly reads the cache; a case that ran out of quota is
// marked and can be run again with -only.
//
// With -plans it only asks the model how it reads each case, and what it
// would search for: no searching, so no network and no quota.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"

	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"zaxis/internal/codectx"
	"zaxis/internal/lang"
	"zaxis/internal/localmodel"
	"zaxis/internal/stuck"
)

type snip struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Code  string `json:"code"`
	Paste string `json:"paste"`
	URL   string `json:"url"`
}

type report struct {
	Summary     string   `json:"summary"`
	Constraints []string `json:"constraints"`
	Searched    []string `json:"searched"`
	Dropped     []struct {
		Phrasing string `json:"phrasing"`
		Reason   string `json:"reason"`
	} `json:"dropped"`
	Reranked bool              `json:"reranked"`
	Notes    map[string]string `json:"notes"`
	Fallback string            `json:"fallback"`
	Timings  struct {
		AnalyzeMS int64 `json:"analyze_ms"`
		SearchMS  int64 `json:"search_ms"`
		RerankMS  int64 `json:"rerank_ms"`
	} `json:"timings"`
}

type output struct {
	Snippets []snip `json:"snippets"`
	Errors   []struct {
		Source string `json:"source"`
		Error  string `json:"error"`
	} `json:"errors"`
	Stuck *report `json:"stuck"`
}

// run is one mode on one case.
type run struct {
	Mode   string   `json:"mode"`
	Hit1   bool     `json:"hit1"`
	Hit3   bool     `json:"hit3"`
	Found  bool     `json:"found"` // a good snippet anywhere in the results
	Count  int      `json:"count"`
	MS     int64    `json:"ms"`
	Top    []string `json:"top"` // titles and URLs of the first 3
	Errors []string `json:"errors,omitempty"`
	Quota  bool     `json:"quota,omitempty"` // a Stack Exchange request failed
	Stuck  *report  `json:"stuck,omitempty"`
}

type result struct {
	Case string `json:"case"`
	Lang string `json:"lang"`
	Runs []run  `json:"runs"`
}

func main() {
	exe := "zaxis"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	zaxis := flag.String("zaxis", filepath.Join("bin", exe), "the zaxis program")
	model := flag.String("model", "gemma3:4b", "the local model")
	modelURL := flag.String("model-url", "", "the local model's API (default Ollama's)")
	only := flag.String("only", "", "run only these cases (comma-separated names)")
	set := flag.String("set", "dev", "which cases: dev (tuned on), heldout (kept apart) or all")
	modes := flag.String("modes", "plain,context,stuck", "which modes to run")
	out := flag.String("out", "", "also write the results as JSON here")
	plans := flag.Bool("plans", false, "only show how the model reads each case and what it would search for")
	from := flag.String("replay", "", "replay the stuck runs of this earlier -out file from the cache, the model ranking live")
	rerankK := flag.Int("k", 0, "with -replay: how many results the model ranks (default: zaxis's)")
	flag.Parse()

	var picked []evalCase
	var chosen []evalCase
	switch *set {
	case "dev":
		chosen = cases
	case "heldout":
		chosen = heldout
	case "all":
		chosen = append(append(chosen, cases...), heldout...)
	default:
		fmt.Fprintln(os.Stderr, "stuckeval: -set is dev, heldout or all")
		os.Exit(2)
	}
	for _, c := range chosen {
		if *only == "" || slices.Contains(strings.Split(*only, ","), c.Name) {
			picked = append(picked, c)
		}
	}
	want := strings.Split(*modes, ",")
	if *plans {
		showPlans(picked, *modelURL, *model, *out)
		return
	}
	if *from != "" {
		replay(picked, *from, *modelURL, *model, *rerankK, *out)
		return
	}

	modelArgs := []string{"--model", *model}
	if *modelURL != "" {
		modelArgs = append(modelArgs, "--model-url", *modelURL)
	}
	if slices.Contains(want, "stuck") {
		start := time.Now()
		cmd := exec.Command(*zaxis, append([]string{"check-model"}, modelArgs...)...)
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintln(os.Stderr, "stuckeval: the local model isn't answering:", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "model loaded in %s\n\n", time.Since(start).Round(100*time.Millisecond))
	}

	var results []result
	for _, c := range picked {
		code, cursor := cursorOf(c.Code)
		good := regexp.MustCompile(c.Good)
		r := result{Case: c.Name, Lang: c.Lang}
		for _, mode := range want {
			args := []string{"search", "--json", "--sources", "stackoverflow", "--limit", "20", "--lang", c.Lang}
			stdin := ""
			switch mode {
			case "context":
				args = append(args, "--context", "-", "--cursor", fmt.Sprint(cursor))
				stdin = code
			case "stuck":
				args = append(args, "--context", "-", "--cursor", fmt.Sprint(cursor), "--stuck")
				args = append(args, modelArgs...)
				stdin = code
			}
			args = append(args, "--", c.Question)
			r.Runs = append(r.Runs, runOne(*zaxis, mode, args, stdin, good))
		}
		results = append(results, r)
		printCase(r)
	}
	printSummary(results, want)
	if *out != "" {
		data, _ := json.MarshalIndent(results, "", "  ")
		if err := os.WriteFile(*out, data, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "stuckeval:", err)
		}
	}
}

type planned struct {
	Case    string          `json:"case"`
	MS      int64           `json:"ms"`
	Plan    stuck.Plan      `json:"plan"`
	Kept    []string        `json:"kept"`
	Dropped []stuck.Dropped `json:"dropped"`
	Error   string          `json:"error,omitempty"`
}

// showPlans runs only the model's first step on each case, the way
// zaxis --stuck does, and the privacy check after it.
func showPlans(picked []evalCase, url, name, out string) {
	m, err := localmodel.New(url, name)
	if err != nil {
		fmt.Fprintln(os.Stderr, "stuckeval:", err)
		os.Exit(2)
	}
	var all []planned
	for _, c := range picked {
		code, cursor := cursorOf(c.Code)
		l, _ := lang.Lookup(c.Lang)
		in := stuck.Input{Question: c.Question, Lang: l, Code: code, Cursor: cursor, Context: codectx.Read(code, cursor, l.ID)}
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		plan, err := stuck.Analyze(ctx, m, in)
		cancel()
		p := planned{Case: c.Name, MS: time.Since(start).Milliseconds(), Plan: plan}
		if err != nil {
			p.Error = err.Error()
		}
		p.Kept, p.Dropped = stuck.Guard(plan.Queries, in)
		all = append(all, p)

		fmt.Printf("── %s (%s, %d ms): %s\n", c.Name, c.Lang, p.MS, c.Question)
		if p.Error != "" {
			fmt.Printf("   ! %s\n", p.Error)
		}
		fmt.Printf("   model: %s\n", plan.Summary)
		for _, q := range p.Kept {
			fmt.Printf("   search: %s\n", q)
		}
		for _, d := range p.Dropped {
			fmt.Printf("   held back: %q (%s)\n", d.Phrasing, d.Reason)
		}
		if len(plan.Constraints) > 0 {
			fmt.Printf("   fits when: %s\n", strings.Join(plan.Constraints, " · "))
		}
		fmt.Println()
	}
	if out != "" {
		data, _ := json.MarshalIndent(all, "", "  ")
		if err := os.WriteFile(out, data, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "stuckeval:", err)
		}
	}
}

// cursorOf removes the ‸ that marks the cursor and returns its line.
func cursorOf(code string) (string, int) {
	i := strings.Index(code, "‸")
	if i < 0 {
		return code, 0
	}
	return strings.Replace(code, "‸", "", 1), strings.Count(code[:i], "\n") + 1
}

func runOne(zaxis, mode string, args []string, stdin string, good *regexp.Regexp) run {
	r := run{Mode: mode}
	cmd := exec.Command(zaxis, args...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	start := time.Now()
	err := cmd.Run()
	r.MS = time.Since(start).Milliseconds()
	var o output
	if jerr := json.Unmarshal(stdout.Bytes(), &o); jerr != nil {
		r.Errors = append(r.Errors, fmt.Sprintf("%v %s", err, strings.TrimSpace(stderr.String())))
		return r
	}
	for _, e := range o.Errors {
		r.Errors = append(r.Errors, e.Source+": "+e.Error)
		// Any failed request (the daily quota, a throttle, a timeout) means
		// this mode saw less of Stack Overflow than the others.
		r.Quota = true
	}
	r.Stuck = o.Stuck
	r.Count = len(o.Snippets)
	for i, s := range o.Snippets {
		code := s.Paste
		if code == "" {
			code = s.Code
		}
		ok := good.MatchString(code)
		if ok {
			r.Found = true
			if i < 3 {
				r.Hit3 = true
			}
			if i == 0 {
				r.Hit1 = true
			}
		}
		if i < 3 {
			mark := " "
			if ok {
				mark = "✓"
			}
			r.Top = append(r.Top, fmt.Sprintf("%s %s <%s>", mark, s.Title, s.URL))
		}
	}
	return r
}

func printCase(r result) {
	fmt.Printf("── %s (%s)\n", r.Case, r.Lang)
	for _, x := range r.Runs {
		fmt.Printf("   %-8s hit@1 %-5v hit@3 %-5v found %-5v %5d ms  %d results", x.Mode, x.Hit1, x.Hit3, x.Found, x.MS, x.Count)
		if x.Quota {
			fmt.Print("  QUOTA")
		}
		fmt.Println()
		if x.Stuck != nil {
			fmt.Printf("            model: %s\n", x.Stuck.Summary)
			fmt.Printf("            searched: %s\n", strings.Join(x.Stuck.Searched, " | "))
			for _, d := range x.Stuck.Dropped {
				fmt.Printf("            dropped: %q (%s)\n", d.Phrasing, d.Reason)
			}
			if x.Stuck.Fallback != "" {
				fmt.Printf("            fallback: %s\n", x.Stuck.Fallback)
			}
			fmt.Printf("            analyze %d ms, search %d ms, rerank %d ms\n", x.Stuck.Timings.AnalyzeMS, x.Stuck.Timings.SearchMS, x.Stuck.Timings.RerankMS)
		}
		for _, t := range x.Top {
			fmt.Printf("            %s\n", t)
		}
		for _, e := range x.Errors {
			fmt.Printf("            ! %s\n", e)
		}
	}
	fmt.Println()
}

func printSummary(results []result, modes []string) {
	fmt.Println("| mode | cases | hit@1 | hit@3 | found at all | median time | p90 time |")
	fmt.Println("| --- | --- | --- | --- | --- | --- | --- |")
	for _, mode := range modes {
		var n, h1, h3, found int
		var ms []int64
		for _, r := range results {
			if skip(r) {
				continue
			}
			for _, x := range r.Runs {
				if x.Mode != mode {
					continue
				}
				n++
				h1 += b2i(x.Hit1)
				h3 += b2i(x.Hit3)
				found += b2i(x.Found)
				ms = append(ms, x.MS)
			}
		}
		fmt.Printf("| %s | %d | %d (%s) | %d (%s) | %d (%s) | %s | %s |\n", mode, n, h1, pct(h1, n), h3, pct(h3, n), found, pct(found, n),
			secs(quantile(ms, 0.5)), secs(quantile(ms, 0.9)))
	}

	var analyze, rerank, added []int64
	var phrasings, dropped, fallbacks, reranked, n int
	for _, r := range results {
		if skip(r) {
			continue
		}
		var ctxMS int64 = -1
		for _, x := range r.Runs {
			if x.Mode == "context" {
				ctxMS = x.MS
			}
		}
		for _, x := range r.Runs {
			if x.Mode != "stuck" || x.Stuck == nil {
				continue
			}
			n++
			analyze = append(analyze, x.Stuck.Timings.AnalyzeMS)
			if x.Stuck.Reranked {
				reranked++
				rerank = append(rerank, x.Stuck.Timings.RerankMS)
			}
			if ctxMS >= 0 {
				added = append(added, x.MS-ctxMS)
			}
			phrasings += len(x.Stuck.Searched) - 1 + len(x.Stuck.Dropped)
			dropped += len(x.Stuck.Dropped)
			if x.Stuck.Fallback != "" {
				fallbacks++
			}
		}
	}
	if n > 0 {
		fmt.Println()
		fmt.Printf("stuck: model analysis median %s (p90 %s); rerank median %s (p90 %s), reranked %d/%d\n",
			secs(quantile(analyze, 0.5)), secs(quantile(analyze, 0.9)), secs(quantile(rerank, 0.5)), secs(quantile(rerank, 0.9)), reranked, n)
		fmt.Printf("stuck: time added over the context search, median %s (p90 %s)\n", secs(quantile(added, 0.5)), secs(quantile(added, 0.9)))
		fmt.Printf("stuck: %d phrasings suggested, %d kept on the computer by the privacy guard; %d fallbacks\n", phrasings, dropped, fallbacks)
	}
	var quota []string
	for _, r := range results {
		if skip(r) {
			quota = append(quota, r.Case)
		}
	}
	if len(quota) > 0 {
		fmt.Printf("left out (Stack Exchange quota ran out; rerun with -only %s)\n", strings.Join(quota, ","))
	}
}

// skip leaves out a case where any mode ran out of quota: its modes
// didn't see the same sources.
func skip(r result) bool {
	for _, x := range r.Runs {
		if x.Quota {
			return true
		}
	}
	return false
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func pct(a, n int) string {
	if n == 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f%%", 100*float64(a)/float64(n))
}

func quantile(xs []int64, q float64) int64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]int64(nil), xs...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[min(len(s)-1, int(q*float64(len(s))))]
}

func secs(ms int64) string {
	return fmt.Sprintf("%.1fs", float64(ms)/1000)
}
