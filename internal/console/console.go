// Package console makes a published console session (a Python prompt,
// IPython, irb, a shell, a SQL client...) pasteable into a file: the prompts
// go, and what the session printed stays, as comments.
//
//	>>> xs = [0, 10, 20, 40]          xs = [0, 10, 20, 40]
//	>>> list(reversed(xs))     →      list(reversed(xs))
//	[40, 20, 10, 0]                   # [40, 20, 10, 0]
//
// Nothing else changes: the code after each prompt is kept exactly as
// published, and the published session itself stays in Snippet.Code.
package console

import (
	"regexp"
	"strings"
)

// A family is one kind of console: its prompt, the prompt it shows on
// continuation lines, and the languages it is a console for.
type family struct {
	langs  []string       // language ids; the first one is enough to try it on code of unknown language
	prompt *regexp.Regexp // group 1 is the code typed after the prompt
	more   *regexp.Regexp // continuation lines; group 1 is the code
	plain  bool           // distinctive enough to try when the language is unknown
}

var families = []family{
	// Python, and Kotlin's REPL, which borrows its prompt.
	{[]string{"python", "kotlin"}, regexp.MustCompile(`^>>>(?: (.*))?$`), regexp.MustCompile(`^\.\.\.(?: (.*))?$`), true},
	// IPython and Jupyter's console.
	{[]string{"python"}, regexp.MustCompile(`^In \[\d*\]: ?(.*)$`), regexp.MustCompile(`^\s+\.\.\.+: ?(.*)$`), true},
	// Ruby: irb (old and new prompts) and pry.
	{[]string{"ruby"}, regexp.MustCompile(`^(?:irb\([^)]*\):\d+(?::\d+)?[>*"'%] ?|\[\d+\] pry\([^)]*\)[>*] ?)(.*)$`), nil, true},
	// Elixir's iex.
	{[]string{"elixir"}, regexp.MustCompile(`^iex(?:\([^)]*\))?> ?(.*)$`), regexp.MustCompile(`^\.\.\.(?:\([^)]*\))?> ?(.*)$`), true},
	// Haskell's ghci.
	{[]string{"haskell"}, regexp.MustCompile(`^(?:ghci|Prelude(?: [\w. ]+)?|λ|\*?[A-Z][\w.]*)>(?: (.*))?$`), regexp.MustCompile(`^ghci\| ?(.*)$`), false},
	// Julia, Scala, Clojure, PHP's interactive shell.
	{[]string{"julia"}, regexp.MustCompile(`^julia> ?(.*)$`), regexp.MustCompile(`^ {7}(.*)$`), true},
	{[]string{"scala"}, regexp.MustCompile(`^scala> ?(.*)$`), regexp.MustCompile(`^\s+\| ?(.*)$`), true},
	{[]string{"clojure"}, regexp.MustCompile(`^[\w.-]+=> ?(.*)$`), nil, false},
	{[]string{"php"}, regexp.MustCompile(`^php > ?(.*)$`), nil, true},
	// SQL clients: mysql, sqlite3, psql.
	{[]string{"sql"}, regexp.MustCompile(`^(?:mysql|mariadb(?: \[[^\]]*\])?|sqlite)> ?(.*)$`), regexp.MustCompile(`^\s+(?:->|\.\.\.>) ?(.*)$`), true},
	{[]string{"sql"}, regexp.MustCompile(`^\w+=[#>] ?(.*)$`), regexp.MustCompile(`^\w+[-'"(]# ?(.*)$`), false},
	// Shells. "$ " is also how people write a command to type, so it's only
	// tried in shell files.
	{[]string{"bash", "zsh", "fish"}, regexp.MustCompile(`^(?:[\w.-]+@[\w.-]+(?::[^$#\s]*)?)?\$ (.*)$`), regexp.MustCompile(`^> (.*)$`), false},
	{[]string{"powershell"}, regexp.MustCompile(`^PS(?: [^>]*)?> ?(.*)$`), regexp.MustCompile(`^>> ?(.*)$`), false},
	// Node, browser consoles, Lua and R all use "> ".
	{[]string{"javascript", "typescript"}, regexp.MustCompile(`^> (.*)$`), regexp.MustCompile(`^\.\.\. ?(.*)$`), false},
	{[]string{"lua"}, regexp.MustCompile(`^> (.*)$`), regexp.MustCompile(`^>> ?(.*)$`), false},
	{[]string{"r"}, regexp.MustCompile(`^> (.*)$`), regexp.MustCompile(`^\+ ?(.*)$`), false},
}

// comments is the line comment of each language a console exists for.
var comments = map[string]string{
	"python": "#", "ruby": "#", "elixir": "#", "julia": "#", "r": "#",
	"bash": "#", "zsh": "#", "fish": "#", "powershell": "#",
	"kotlin": "//", "scala": "//", "php": "//", "javascript": "//", "typescript": "//",
	"haskell": "--", "sql": "--", "lua": "--",
	"clojure": ";;",
}

// Paste returns the session in code as code you can paste into a file of
// the given language, or "" when code isn't a console session. lang is a
// language id ("python"); "" means unknown, and then only prompts nobody
// would mistake for code are recognised (">>>", "In [1]:", "irb>"...).
func Paste(code, lang string) string {
	lines := strings.Split(strings.ReplaceAll(code, "\r\n", "\n"), "\n")
	first := -1
	for i, l := range lines {
		if strings.TrimSpace(l) != "" {
			first = i
			break
		}
	}
	if first < 0 {
		return ""
	}
	for _, f := range families {
		if !f.applies(lang) || !f.prompt.MatchString(lines[first]) {
			continue
		}
		comment := comments[lang]
		if comment == "" {
			comment = comments[f.langs[0]]
		}
		return f.paste(lines[first:], comment)
	}
	return ""
}

func (f family) applies(lang string) bool {
	if lang == "" {
		return f.plain
	}
	for _, l := range f.langs {
		if l == lang {
			return true
		}
	}
	return false
}

// paste walks the session: prompt lines and their continuations are code,
// anything else the session printed becomes a comment.
func (f family) paste(lines []string, comment string) string {
	out := make([]string, 0, len(lines))
	inCode := false // the last line was code, so a continuation may follow
	codeLines := 0
	for _, l := range lines {
		l = strings.TrimRight(l, " \t")
		switch m := f.prompt.FindStringSubmatch(l); {
		case m != nil:
			out = append(out, m[1])
			inCode = true
			codeLines++
		case inCode && f.more != nil && f.more.MatchString(l):
			out = append(out, f.more.FindStringSubmatch(l)[1])
			codeLines++
		case l == "":
			out = append(out, "")
			inCode = false
		default:
			out = append(out, comment+" "+l)
			inCode = false
		}
	}
	if codeLines == 0 {
		return ""
	}
	// Continuation lines that only end a block ("...") leave blank lines;
	// keep at most one in a row, and none at the end.
	var clean []string
	for _, l := range out {
		if strings.TrimSpace(l) == "" && (len(clean) == 0 || strings.TrimSpace(clean[len(clean)-1]) == "") {
			continue
		}
		clean = append(clean, l)
	}
	for len(clean) > 0 && strings.TrimSpace(clean[len(clean)-1]) == "" {
		clean = clean[:len(clean)-1]
	}
	return strings.Join(clean, "\n")
}
