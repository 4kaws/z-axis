// Package codectx reads the code around the cursor, without any AI, for
// what can make a search more specific: the libraries the file imports and
// uses near the cursor ("import pandas as pd" and pd.read_csv calls), and
// the function the cursor is in. The code itself never leaves the computer;
// at most a library's name goes into a search.
package codectx

import (
	"regexp"
	"sort"
	"strings"

	"zaxis/internal/query"
)

// Library is a library the code imports.
type Library struct {
	Name    string   `json:"name"`              // as people search for it: "pandas", "opencv"
	Tag     string   `json:"-"`                 // its Stack Overflow tag: "pandas", "reactjs"
	Aliases []string `json:"aliases,omitempty"` // what the code calls it: "pd", or names imported from it
	Near    int      `json:"near"`              // uses near the cursor
	Uses    int      `json:"uses"`              // uses in the whole file
	std     bool     // part of the language's standard library
	module  string   // as the code names it: "cv2", "react-dom"
}

// Context is what the code around the cursor says about a question.
type Context struct {
	Libraries []Library `json:"libraries,omitempty"` // most used near the cursor first; no standard library
	Function  string    `json:"function,omitempty"`  // the function the cursor is in
	Focus     string    `json:"focus,omitempty"`     // the library a search should be about, if any
	Words     []string  `json:"-"`                   // the function's name as words
	focus     *Library
}

// FocusLibrary is the library the code around the cursor uses most, if it
// uses one near the cursor at all.
func (c Context) FocusLibrary() *Library { return c.focus }

// Strong reports whether the focus library is used enough near the cursor
// to put its name into a general web search.
func (c Context) Strong() bool { return c.focus != nil && c.focus.Near >= 2 }

// Empty reports whether there's nothing to use.
func (c Context) Empty() bool { return len(c.Libraries) == 0 && c.Function == "" }

// Lines around the cursor that count as "near".
const before, after = 40, 15

// Read looks at a file's code. cursor is the cursor's line, from 1; 0 means
// unknown, and then the whole file counts as near.
func Read(code string, cursor int, langID string) Context {
	lines := strings.Split(strings.ReplaceAll(code, "\r\n", "\n"), "\n")
	near := code
	if cursor > 0 {
		from := max(0, cursor-1-before)
		to := min(len(lines), cursor+after)
		if from < to {
			near = strings.Join(lines[from:to], "\n")
		}
	}

	var ctx Context
	for _, lib := range imports(code, langID) {
		if lib.std {
			continue
		}
		for _, a := range lib.Aliases {
			lib.Near += uses(near, a)
			lib.Uses += uses(code, a)
		}
		ctx.Libraries = append(ctx.Libraries, lib)
	}
	sort.SliceStable(ctx.Libraries, func(i, j int) bool {
		a, b := ctx.Libraries[i], ctx.Libraries[j]
		if a.Near != b.Near {
			return a.Near > b.Near
		}
		return a.Uses > b.Uses
	})
	if len(ctx.Libraries) > 0 && ctx.Libraries[0].Near > 0 {
		ctx.focus = &ctx.Libraries[0]
		ctx.Focus = ctx.focus.Name
	}

	if cursor <= 0 {
		cursor = len(lines)
	}
	ctx.Function, _ = enclosingFunction(lines, cursor)
	for _, w := range query.Words(ctx.Function) {
		if !generic[w] && len(w) > 2 {
			ctx.Words = append(ctx.Words, w)
		}
	}
	return ctx
}

// uses counts a name used as a library: "pd.", "gin.", "Flask(", "serde::".
func uses(code, alias string) int {
	if alias == "" {
		return 0
	}
	re, err := regexp.Compile(`(^|[^\w.$])` + regexp.QuoteMeta(alias) + `\s*(\.|\(|::|<)`)
	if err != nil {
		return 0
	}
	return len(re.FindAllStringIndex(code, -1))
}

var (
	pyImport     = regexp.MustCompile(`(?m)^\s*import\s+([\w., ]+?)\s*(?:#.*)?$`)
	pyFrom       = regexp.MustCompile(`(?m)^\s*from\s+([\w.]+)\s+import\s+\(?([\w, ]+)`)
	jsImport     = regexp.MustCompile(`(?m)^\s*import\s+(?:type\s+)?([^'";]*?)\s*from\s*['"]([^'"]+)['"]`)
	jsRequire    = regexp.MustCompile(`(?:const|let|var)\s+(\{[^}]*\}|\w+)\s*=\s*require\(\s*['"]([^'"]+)['"]\s*\)`)
	goImport     = regexp.MustCompile(`(?m)^\s*(?:import\s+)?(\w+\s+|\.\s+|_\s+)?"([\w./-]+)"\s*$`)
	rustUse      = regexp.MustCompile(`(?m)^\s*(?:pub\s+)?use\s+(\w+)::|^\s*extern\s+crate\s+(\w+)`)
	javaImport   = regexp.MustCompile(`(?m)^\s*import\s+(?:static\s+)?([\w.]+)`)
	csUsing      = regexp.MustCompile(`(?m)^\s*using\s+([\w.]+)\s*;`)
	rubyRequire  = regexp.MustCompile(`(?m)^\s*require\s+['"]([\w/-]+)['"]`)
	phpUse       = regexp.MustCompile(`(?m)^\s*use\s+([\w\\]+)`)
	cInclude     = regexp.MustCompile(`(?m)^\s*#\s*include\s*[<"]([\w.+-]+)/`)
	identifier   = regexp.MustCompile(`[A-Za-z_$][\w$]*`)
	versionSuffx = regexp.MustCompile(`^v\d+$`)
)

func imports(code, langID string) []Library {
	var libs []Library
	byName := map[string]int{}
	add := func(module string, std bool, aliases ...string) {
		name, tag := normalize(module)
		if name == "" {
			return
		}
		if i, ok := byName[name]; ok {
			libs[i].Aliases = appendNew(libs[i].Aliases, aliases...)
			return
		}
		byName[name] = len(libs)
		libs = append(libs, Library{Name: name, Tag: tag, Aliases: appendNew(nil, aliases...), std: std, module: module})
	}

	switch langID {
	case "python":
		for _, m := range pyImport.FindAllStringSubmatch(code, -1) {
			for _, part := range strings.Split(m[1], ",") {
				f := strings.Fields(part)
				if len(f) == 0 {
					continue
				}
				top := strings.Split(f[0], ".")[0]
				alias := top
				if len(f) == 3 && f[1] == "as" {
					alias = f[2]
				}
				add(top, pythonStd[top], alias, top)
			}
		}
		for _, m := range pyFrom.FindAllStringSubmatch(code, -1) {
			top := strings.Split(m[1], ".")[0]
			if top == "" || top == "__future__" {
				continue // relative imports are the project's own code
			}
			add(top, pythonStd[top], append(names(m[2]), top)...)
		}
	case "javascript", "typescript":
		for _, m := range jsImport.FindAllStringSubmatch(code, -1) {
			if pkg, std := jsPackage(m[2]); pkg != "" {
				add(pkg, std, names(m[1])...)
			}
		}
		for _, m := range jsRequire.FindAllStringSubmatch(code, -1) {
			if pkg, std := jsPackage(m[2]); pkg != "" {
				add(pkg, std, names(m[1])...)
			}
		}
	case "go":
		for _, m := range goImport.FindAllStringSubmatch(goImports(code), -1) {
			path := m[2]
			parts := strings.Split(path, "/")
			last := parts[len(parts)-1]
			if versionSuffx.MatchString(last) && len(parts) > 1 {
				last = parts[len(parts)-2]
			}
			alias := strings.TrimSpace(m[1])
			if alias == "" || alias == "_" || alias == "." {
				alias = last
			}
			add(last, !strings.Contains(parts[0], "."), alias)
		}
	case "rust":
		for _, m := range rustUse.FindAllStringSubmatch(code, -1) {
			crate := m[1] + m[2]
			switch crate {
			case "std", "core", "alloc", "crate", "self", "super":
				continue
			}
			add(crate, false, crate)
		}
	case "java", "kotlin", "scala":
		for _, m := range javaImport.FindAllStringSubmatch(code, -1) {
			parts := strings.Split(m[1], ".")
			switch parts[0] {
			case "java", "javax", "kotlin", "kotlinx", "scala", "android", "jdk", "sun":
				continue
			}
			name := parts[0]
			if len(parts) >= 3 && orgPrefix[parts[0]] {
				name = parts[1]
				if len(parts) >= 4 && vendors[parts[1]] {
					name = parts[2]
				}
			}
			add(name, false, parts[len(parts)-1])
		}
	case "csharp":
		for _, m := range csUsing.FindAllStringSubmatch(code, -1) {
			first := strings.Split(m[1], ".")[0]
			if first == "System" || first == "Microsoft" {
				continue
			}
			add(first, false, first)
		}
	case "ruby":
		for _, m := range rubyRequire.FindAllStringSubmatch(code, -1) {
			top := strings.Split(m[1], "/")[0]
			add(top, rubyStd[top], strings.ToUpper(top[:1])+top[1:])
		}
	case "php":
		for _, m := range phpUse.FindAllStringSubmatch(code, -1) {
			parts := strings.Split(m[1], `\`)
			add(strings.ToLower(parts[0]), false, parts[len(parts)-1])
		}
	case "c", "cpp":
		for _, m := range cInclude.FindAllStringSubmatch(code, -1) {
			add(m[1], false, m[1])
		}
	}
	return libs
}

// goImports keeps only a Go file's import declarations.
func goImports(code string) string {
	var b strings.Builder
	inBlock := false
	for _, l := range strings.Split(code, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "import ("):
			inBlock = true
		case inBlock && t == ")":
			inBlock = false
		case inBlock || strings.HasPrefix(t, "import "):
			b.WriteString(t + "\n")
		}
	}
	return b.String()
}

func jsPackage(spec string) (string, bool) {
	spec = strings.TrimPrefix(spec, "node:")
	if spec == "" || strings.HasPrefix(spec, ".") || strings.HasPrefix(spec, "/") {
		return "", false // the project's own files
	}
	parts := strings.Split(spec, "/")
	if strings.HasPrefix(parts[0], "@") {
		return strings.TrimPrefix(parts[0], "@"), false
	}
	return parts[0], nodeStd[parts[0]]
}

// names are the identifiers a clause like "{ useState, useEffect }" or
// "Flask, request" brings in.
func names(clause string) []string {
	var out []string
	skip := map[string]bool{"as": true, "type": true, "default": true}
	for _, id := range identifier.FindAllString(clause, -1) {
		if !skip[id] {
			out = append(out, id)
		}
	}
	return out
}

func appendNew(list []string, items ...string) []string {
	for _, it := range items {
		dup := it == ""
		for _, x := range list {
			if x == it {
				dup = true
			}
		}
		if !dup {
			list = append(list, it)
		}
	}
	return list
}

// enclosingFunction finds the nearest function definition at or above the
// cursor, within 80 lines, and its line (from 1).
func enclosingFunction(lines []string, cursor int) (string, int) {
	for i := min(cursor, len(lines)) - 1; i >= 0 && i >= cursor-80; i-- {
		if m := funcDef.FindStringSubmatch(lines[i]); m != nil {
			for _, g := range m[1:] {
				if g != "" {
					return g, i + 1
				}
			}
		}
	}
	return "", 0
}

// FunctionAt returns the function the cursor is in and the line where its
// definition starts (from 1), or "" and 0. cursor 0 means the end of the file.
func FunctionAt(code string, cursor int) (string, int) {
	lines := strings.Split(strings.ReplaceAll(code, "\r\n", "\n"), "\n")
	if cursor <= 0 {
		cursor = len(lines)
	}
	return enclosingFunction(lines, cursor)
}

// Imported lists the names that the file's imports make public knowledge:
// every module it imports (standard library or not, as written and as
// people search for it) and the names it takes from standard-library
// modules ("lru_cache" from functools). Names taken from other modules
// aren't listed: they could be the project's own.
func Imported(code, langID string) []string {
	var out []string
	for _, lib := range imports(code, langID) {
		out = appendNew(out, lib.Name, lib.Tag, lib.module)
		if lib.std {
			out = appendNew(out, lib.Aliases...)
		}
	}
	return out
}

// Std lists what the file calls the standard-library modules it imports
// ("json", "os", "fs"): what it reaches through them (json.Unmarshal) is
// public too. Other modules aren't listed: they could be the project's own.
func Std(code, langID string) []string {
	var out []string
	for _, lib := range imports(code, langID) {
		if lib.std {
			out = appendNew(out, lib.Name)
			out = appendNew(out, lib.Aliases...)
		}
	}
	return out
}

var funcDef = regexp.MustCompile(`^\s*(?:export\s+)?(?:pub(?:\([^)]*\))?\s+)?(?:async\s+)?(?:def|func|fn|function|fun|sub)\s+(?:\([^)]*\)\s*)?(\w+)|^\s*(?:export\s+)?(?:const|let|var)\s+(\w+)\s*=\s*(?:async\s*)?(?:\([^)]*\)|\w+)\s*=>`)

// Names too general to say anything about a question.
var generic = map[string]bool{
	"main": true, "init": true, "test": true, "run": true, "get": true, "set": true, "handle": true,
	"handler": true, "foo": true, "bar": true, "baz": true, "func": true, "helper": true, "do": true,
	"new": true, "app": true, "index": true, "default": true, "setup": true,
}

// Libraries better known by another name, or tagged differently on Stack Overflow.
var renames = map[string][2]string{
	"cv2":             {"opencv", "opencv"},
	"opencv2":         {"opencv", "opencv"},
	"bs4":             {"beautifulsoup", "beautifulsoup"},
	"sklearn":         {"scikit-learn", "scikit-learn"},
	"torch":           {"pytorch", "pytorch"},
	"pil":             {"pillow", "python-imaging-library"},
	"yaml":            {"pyyaml", "pyyaml"},
	"requests":        {"requests", "python-requests"},
	"react":           {"react", "reactjs"},
	"react-dom":       {"react", "reactjs"},
	"vue":             {"vue", "vue.js"},
	"next":            {"next.js", "next.js"},
	"angular":         {"angular", "angular"},
	"gin":             {"gin", "go-gin"},
	"tokio":           {"tokio", "rust-tokio"},
	"newtonsoft":      {"json.net", "json.net"},
	"nlohmann":        {"nlohmann json", "nlohmann-json"},
	"springframework": {"spring", "spring"},
}

func normalize(module string) (name, tag string) {
	key := strings.ToLower(module)
	if r, ok := renames[key]; ok {
		return r[0], r[1]
	}
	return key, key
}

var orgPrefix = map[string]bool{"com": true, "org": true, "io": true, "net": true, "dev": true, "me": true}
var vendors = map[string]bool{"google": true, "apache": true, "fasterxml": true, "jetbrains": true, "squareup": true, "github": true}

var pythonStd = setOf(`abc argparse array ast asyncio base64 bisect builtins calendar cmath collections concurrent
	contextlib copy csv ctypes dataclasses datetime decimal difflib enum errno fnmatch fractions functools gc getpass
	glob gzip hashlib heapq hmac html http importlib inspect io ipaddress itertools json logging math mimetypes
	multiprocessing operator os pathlib pickle platform pprint queue random re secrets select shlex shutil signal
	socket sqlite3 ssl statistics string struct subprocess sys tempfile textwrap threading time timeit tkinter
	traceback types typing unicodedata unittest urllib uuid warnings weakref xml zipfile zlib`)
var nodeStd = setOf(`assert buffer child_process cluster crypto dgram dns events fs http http2 https net os path
	process querystring readline stream string_decoder timers tls url util v8 vm worker_threads zlib`)
var rubyStd = setOf(`json set date time fileutils open-uri net csv yaml securerandom digest optparse pp logger`)

func setOf(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}
