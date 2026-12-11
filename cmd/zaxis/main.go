// Command zaxis finds code that people published on the web for a question
// and prints it with its source, author and license. It never writes code.
// Editor plugins run `zaxis search --json` and draw the results.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"zaxis/internal/codectx"
	"zaxis/internal/engine"
	"zaxis/internal/httpcache"
	"zaxis/internal/lang"
	"zaxis/internal/license"
	"zaxis/internal/localmodel"
	"zaxis/internal/query"
	"zaxis/internal/source"
	"zaxis/internal/source/github"
	"zaxis/internal/source/stackoverflow"
	"zaxis/internal/source/web"
	"zaxis/internal/stuck"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

const version = "0.1.0-dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "search":
		return search(args[1:], stdout, stderr)
	case "check-model":
		return checkModel(args[1:], stdout, stderr)
	case "version", "--version":
		fmt.Fprintln(stdout, "zaxis", version)
		return 0
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	}
	return search(args, stdout, stderr)
}

func usage(w io.Writer) {
	fmt.Fprint(w, `zaxis finds code that people published on the web, with its source and license.

Usage:
  zaxis search [flags] <question>
  zaxis <question>            same as search
  zaxis check-model [--model-url <url>] [--model <name>] [--json]
                              load the local model for --stuck and say whether it answers
  zaxis version

Flags (they can go anywhere; put the question after -- if it starts with -):
  --lang <name>      language, as an editor names it: python, go, cpp, typescriptreact...
  --license <list>   any (default), permissive, known, a kind (share-alike, copyleft...)
                     or SPDX ids like MIT,Apache-2.0
  --limit <n>        maximum snippets (default 20)
  --json             print JSON, for editor plugins
  --web              also search the rest of the web: docs, tutorials, blogs
  --engine <name>    how --web finds pages (implies --web):
                       duckduckgo  no account needed (the default)
                       searxng     your own SearXNG instance, set ZAXIS_SEARXNG_URL
                       brave       Brave Search API, set ZAXIS_BRAVE_KEY
                       claude      Claude with web search, an AI model (optional, paid)
  --sources <list>   exactly these sources: stackoverflow, github, web
  --context <file>   the file you're editing (- reads it from stdin), to make the
                     search fit your code: the libraries it uses near the cursor
                     and the function you're in. The code stays on your computer.
  --cursor <line>    the cursor's line in that file, from 1
  --stuck            "I'm stuck here": a model on your own computer reads the code
                     near the cursor (from --context) and the question, suggests
                     searches, and puts the snippets that fit your code first. It
                     never writes or changes code. Off unless you pass it.
  --model-url <url>  the local model's OpenAI-compatible API (default
                     http://localhost:11434/v1, Ollama; LM Studio :1234/v1,
                     llama-server :8080/v1). Must be this computer or your network.
  --model <name>     the local model (default qwen2.5-coder:7b)
  --model-timeout <d> give up on the local model after this, per step (default 20s)
  --no-cache         don't read or write the response cache
  --timeout <d>      give up on slow sources (default 15s, 30s with web, 90s with claude)

Environment:
  ZAXIS_STACKEXCHANGE_KEY   Stack Exchange app key: 10,000 requests a day instead of 300
  GITHUB_TOKEN              also search GitHub (its code search API needs a token)
  ZAXIS_WEB=1               same as --web
  ZAXIS_WEB_ENGINE          same as --engine
  ZAXIS_SEARXNG_URL         SearXNG instance with JSON output on, e.g. http://localhost:8888
  ZAXIS_BRAVE_KEY           Brave Search API key
  ANTHROPIC_API_KEY         for --engine claude, unless you signed in with "ant auth login"
  ZAXIS_WEB_MODEL           Claude model for --engine claude (default claude-opus-5-5)
  ZAXIS_WEB_EFFORT          low (default), medium, high, xhigh or max
  ZAXIS_LOCAL_URL           same as --model-url
  ZAXIS_LOCAL_MODEL         same as --model
  ZAXIS_LOCAL_TIMEOUT       same as --model-timeout

No AI model is used unless you pick --engine claude or pass --stuck. Whatever
finds the pages, zaxis downloads each page and copies the code from it itself,
so every snippet is exactly what its page shows. With --stuck, your code goes
only to the model on your computer; a search phrasing it suggests is dropped if
it uses a name, string or number from your code.
`)
}

func search(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { usage(stderr) }
	langName := fs.String("lang", "", "")
	licenseSpec := fs.String("license", "any", "")
	limit := fs.Int("limit", 20, "")
	asJSON := fs.Bool("json", false, "")
	noCache := fs.Bool("no-cache", false, "")
	timeout := fs.Duration("timeout", 0, "")
	sourceList := fs.String("sources", "", "")
	useWeb := fs.Bool("web", false, "")
	engineName := fs.String("engine", "", "")
	contextFile := fs.String("context", "", "")
	cursor := fs.Int("cursor", 0, "")
	stuckMode := fs.Bool("stuck", false, "")
	modelURL := fs.String("model-url", "", "")
	modelName := fs.String("model", "", "")
	modelTimeout := fs.Duration("model-timeout", 0, "")

	words, err := parseInterspersed(fs, args)
	if err != nil {
		return 2
	}
	text := strings.TrimSpace(strings.Join(words, " "))
	if text == "" {
		fmt.Fprintln(stderr, "zaxis: ask a question, e.g. zaxis search --lang python reverse a list")
		return 2
	}
	filter, err := license.ParseFilter(*licenseSpec)
	if err != nil {
		fmt.Fprintln(stderr, "zaxis:", err)
		return 2
	}

	// The local model is checked first: an address off this computer is a
	// mistake to stop at, before anything is read or searched.
	var model *localmodel.Client
	if *stuckMode {
		model, err = localmodel.New(firstNonEmpty(*modelURL, os.Getenv("ZAXIS_LOCAL_URL")), firstNonEmpty(*modelName, os.Getenv("ZAXIS_LOCAL_MODEL")))
		if err != nil {
			fmt.Fprintln(stderr, "zaxis: --stuck:", err)
			return 2
		}
		if *modelTimeout <= 0 {
			*modelTimeout, _ = time.ParseDuration(os.Getenv("ZAXIS_LOCAL_TIMEOUT"))
		}
	}

	l, _ := lang.Lookup(*langName)
	q := source.Query{Text: text, Keywords: query.Keywords(text, l.Words()), Lang: l}
	var code string
	if *contextFile != "" {
		code, err = readContext(*contextFile)
		if err != nil {
			fmt.Fprintln(stderr, "zaxis: --context:", err)
			return 2
		}
		q.Context = codectx.Read(code, *cursor, l.ID)
	}

	client := &httpcache.Client{
		HTTP:      &http.Client{Timeout: 20 * time.Second},
		TTL:       7 * 24 * time.Hour,
		UserAgent: "zaxis/" + version,
	}
	if dir, err := os.UserCacheDir(); err == nil && !*noCache {
		client.Dir = filepath.Join(dir, "zaxis", "http")
	}

	ghToken := firstEnv("ZAXIS_GITHUB_TOKEN", "GITHUB_TOKEN")
	names := strings.Split(*sourceList, ",")
	if strings.TrimSpace(*sourceList) == "" {
		names = []string{"stackoverflow"}
		if ghToken != "" {
			names = append(names, "github")
		}
		if *useWeb || *engineName != "" || os.Getenv("ZAXIS_WEB") == "1" {
			names = append(names, "web")
		}
	}
	var sources, notWeb []source.Source
	usesWeb, usesAI := false, false
	for _, name := range names {
		switch strings.TrimSpace(strings.ToLower(name)) {
		case "stackoverflow", "so":
			sources = append(sources, &stackoverflow.Source{Client: client, Key: os.Getenv("ZAXIS_STACKEXCHANGE_KEY")})
		case "github", "gh":
			sources = append(sources, &github.Source{Client: client, Token: ghToken})
		case "web":
			finder, ai, err := webFinder(firstNonEmpty(*engineName, os.Getenv("ZAXIS_WEB_ENGINE")), client)
			if err != nil {
				fmt.Fprintln(stderr, "zaxis:", err)
				return 2
			}
			usesWeb, usesAI = true, ai
			sources = append(sources, &web.Source{Client: client, Finder: finder})
		case "":
		default:
			fmt.Fprintf(stderr, "zaxis: unknown source %q: use stackoverflow, github or web\n", name)
			return 2
		}
	}
	if *timeout <= 0 {
		switch {
		case usesAI:
			*timeout = 90 * time.Second // the model searches, then every page is downloaded
		case usesWeb:
			*timeout = 30 * time.Second
		default:
			*timeout = 15 * time.Second
		}
	}

	for _, s := range sources {
		if s.Name() != "web" {
			notWeb = append(notWeb, s)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	eng := &engine.Engine{Sources: sources, Timeout: *timeout}
	var out output
	if model != nil {
		// Search engines pause a computer that asks too often, so the web
		// gets the question and the model's first phrasing only.
		few := &engine.Engine{Sources: notWeb, Timeout: *timeout}
		search := func(ctx context.Context, q source.Query, i int) engine.Result {
			e := eng
			if i >= 2 {
				e = few
			}
			return e.Search(ctx, q, engine.Options{License: filter})
		}
		res, rep := stuck.Run(ctx, model, stuck.Input{Question: text, Lang: l, Code: code, Cursor: *cursor, Context: q.Context},
			search, stuck.Options{Model: model.Model, Timeout: *modelTimeout, Limit: *limit})
		out = output{Result: res, Stuck: &rep}
	} else {
		out = output{Result: eng.Search(ctx, q, engine.Options{Limit: *limit, License: filter})}
	}
	res := out.Result

	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(out); err != nil {
			fmt.Fprintln(stderr, "zaxis:", err)
			return 1
		}
		return 0
	}
	if out.Stuck != nil {
		printStuck(stdout, *out.Stuck)
	}
	printText(stdout, res, out.notes())
	if ghToken == "" && strings.TrimSpace(*sourceList) == "" {
		fmt.Fprintln(stdout, "Tip: add --web to search docs, tutorials and blogs too, and set GITHUB_TOKEN to search GitHub.")
	}
	if len(res.Snippets) == 0 && len(res.Errors) > 0 {
		return 1
	}
	return 0
}

// parseInterspersed parses flags placed before, between or after the words
// of the question. Everything after "--" is part of the question.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var words []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return words, nil
		}
		if used := len(args) - len(rest); used > 0 && args[used-1] == "--" {
			return append(words, rest...), nil
		}
		words = append(words, rest[0])
		args = rest[1:]
	}
}

// output is what `zaxis search --json` prints: the results, and with
// --stuck what the local model added, kept apart from every snippet.
type output struct {
	engine.Result
	Stuck *stuck.Report `json:"stuck,omitempty"`
}

func (o output) notes() map[string]string {
	if o.Stuck == nil {
		return nil
	}
	return o.Stuck.Notes
}

// printStuck says what the local model made of the situation, marked as
// the model's words.
func printStuck(w io.Writer, rep stuck.Report) {
	if rep.Summary != "" {
		fmt.Fprintf(w, "Local model (%s): %s\n", rep.Model, rep.Summary)
	}
	if len(rep.Constraints) > 0 {
		fmt.Fprintf(w, "   it should: %s\n", strings.Join(rep.Constraints, "; "))
	}
	fmt.Fprintf(w, "   searched: %s\n", strings.Join(rep.Searched, " | "))
	for _, d := range rep.Dropped {
		fmt.Fprintf(w, "   kept on this computer: %q (%s)\n", d.Phrasing, d.Reason)
	}
	if rep.Fallback != "" {
		fmt.Fprintf(w, "   %s\n", rep.Fallback)
	}
	fmt.Fprintln(w)
}

func printText(w io.Writer, res engine.Result, notes map[string]string) {
	for i, s := range res.Snippets {
		meta := []string{s.License.Short(), s.Source}
		switch s.Source {
		case "github":
			meta = append(meta, fmt.Sprintf("%d stars", s.Votes))
		case "stackoverflow":
			meta = append(meta, fmt.Sprintf("%d votes", s.Votes))
		}
		if s.Accepted {
			meta = append(meta, "accepted")
		}
		code := s.Code
		if s.Paste != "" {
			code = s.Paste
			meta = append(meta, "console session, prompts removed")
		}
		fmt.Fprintf(w, "── %d. %s\n   %s\n   %s\n", i+1, s.Title, strings.Join(meta, " · "), s.Attribution)
		if note := notes[s.ID]; note != "" {
			fmt.Fprintf(w, "   ✦ the local model's note: %s\n", note)
		}
		fmt.Fprintln(w)
		if s.TextBefore != "" {
			fmt.Fprintf(w, "%s\n\n", quote(s.TextBefore))
		}
		fmt.Fprintf(w, "%s\n\n", code)
		if s.TextAfter != "" {
			fmt.Fprintf(w, "%s\n\n", quote(s.TextAfter))
		}
	}
	if len(res.Snippets) == 0 {
		fmt.Fprintln(w, "No snippets found.")
	}
	for _, e := range res.Errors {
		fmt.Fprintf(w, "! %s: %s\n", e.Source, e.Error)
	}
}

// quote marks the author's words around the code, so they aren't taken
// for part of it.
func quote(text string) string {
	return "   │ " + strings.ReplaceAll(text, "\n", "\n   │ ")
}

// checkModel loads the local model and says whether it answers. Editors
// run it when "I'm stuck here" opens, so the model is in memory by the time
// the question is typed.
func checkModel(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check-model", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { usage(stderr) }
	modelURL := fs.String("model-url", "", "")
	modelName := fs.String("model", "", "")
	timeout := fs.Duration("timeout", 2*time.Minute, "") // a first load from disk can be slow
	asJSON := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	type status struct {
		OK    bool   `json:"ok"`
		URL   string `json:"url,omitempty"`
		Model string `json:"model,omitempty"`
		MS    int64  `json:"ms"`
		Error string `json:"error,omitempty"`
	}
	var st status
	m, err := localmodel.New(firstNonEmpty(*modelURL, os.Getenv("ZAXIS_LOCAL_URL")), firstNonEmpty(*modelName, os.Getenv("ZAXIS_LOCAL_MODEL")))
	if err == nil {
		st.URL, st.Model = m.BaseURL, m.Model
		ctx, cancel := context.WithTimeout(context.Background(), *timeout)
		start := time.Now()
		err = m.Ping(ctx)
		cancel()
		st.MS = time.Since(start).Milliseconds()
	}
	st.OK = err == nil
	if err != nil {
		st.Error = err.Error()
	}
	if *asJSON {
		json.NewEncoder(stdout).Encode(st)
	} else if st.OK {
		fmt.Fprintf(stdout, "%s at %s answered in %.1fs\n", st.Model, st.URL, float64(st.MS)/1000)
	} else {
		fmt.Fprintln(stderr, "zaxis:", st.Error)
	}
	if !st.OK {
		return 1
	}
	return 0
}

// readContext reads the file being edited, or stdin for "-". Only the
// first 2 MB count: imports are at the top, and the cursor is rarely
// deeper in a file people search from.
func readContext(name string) (string, error) {
	var r io.Reader = os.Stdin
	if name != "-" {
		f, err := os.Open(name)
		if err != nil {
			return "", err
		}
		defer f.Close()
		r = f
	}
	b, err := io.ReadAll(io.LimitReader(r, 2<<20))
	return string(b), err
}

// webFinder picks what finds pages for the web source. Only "claude" uses
// an AI model; without a name it's the first search engine set up, which is
// DuckDuckGo when nothing is.
func webFinder(name string, client *httpcache.Client) (finder web.Finder, ai bool, err error) {
	searx, brave := os.Getenv("ZAXIS_SEARXNG_URL"), os.Getenv("ZAXIS_BRAVE_KEY")
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "":
		switch {
		case searx != "":
			return &web.SearXNG{Client: client, BaseURL: searx}, false, nil
		case brave != "":
			return &web.Brave{Client: client, Key: brave}, false, nil
		}
		return &web.DuckDuckGo{Client: client}, false, nil
	case "duckduckgo", "ddg":
		return &web.DuckDuckGo{Client: client}, false, nil
	case "searxng", "searx":
		if searx == "" {
			return nil, false, fmt.Errorf("--engine searxng needs ZAXIS_SEARXNG_URL, the address of your SearXNG instance")
		}
		return &web.SearXNG{Client: client, BaseURL: searx}, false, nil
	case "brave":
		if brave == "" {
			return nil, false, fmt.Errorf("--engine brave needs ZAXIS_BRAVE_KEY, a Brave Search API key")
		}
		return &web.Brave{Client: client, Key: brave}, false, nil
	case "claude":
		return &web.ClaudeFinder{
			// Credentials come from ANTHROPIC_API_KEY or an `ant auth login` profile.
			Client: anthropic.NewClient(),
			Model:  os.Getenv("ZAXIS_WEB_MODEL"),
			Effort: os.Getenv("ZAXIS_WEB_EFFORT"),
		}, true, nil
	}
	return nil, false, fmt.Errorf("unknown search engine %q: use duckduckgo, searxng, brave or claude", name)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func firstEnv(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}
