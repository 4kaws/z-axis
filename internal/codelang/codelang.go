// Package codelang tells, without any AI, whether a block of code is in the
// language you asked for, so a Python question doesn't show C++, Java,
// shell commands or program output. It trusts the label a page gives a
// block (class="language-python", "lang-cpp") and otherwise looks for the
// signs each language leaves: "def f():" and "elif" for Python,
// "#include <" and "std::" for C++, ":=" and "fmt." for Go, and so on.
package codelang

import (
	"regexp"
	"strings"

	"zaxis/internal/lang"
)

type sign struct {
	re    *regexp.Regexp
	langs []string
	w     int // weight of one occurrence; each sign counts at most 3 times
}

func s(pattern, langs string, w int) sign {
	return sign{regexp.MustCompile(pattern), strings.Fields(langs), w}
}

const cLike = "c cpp java csharp javascript typescript php rust"

var signs = []sign{
	// Python
	s(`(?m)^\s*def \w+\(.*\)\s*(->\s*[^:]+)?:\s*(#.*)?$`, "python", 3),
	s(`(?m)^\s*(from [\w.]+ import \S|import [\w.]+(\s+as \w+)?\s*$)`, "python", 3),
	s(`(?m)^\s*(if|elif|else|for|while|with|try|except|finally|class)\b[^;{]*:\s*(#.*)?$`, "python", 2),
	s(`\belif\b|__\w+__|(?m)^(>>>|\.\.\.) `, "python", 3),
	s(`\b(None|True|False)\b|\bself\.|\bin range\(|\blen\(|\bprint\(`, "python", 1),
	s(`(?m)^\s*[A-Za-z_][\w.\[\]]*\s*=\s*[^=;\s].*[^;\s]\s*$`, "python ruby lua", 1),

	// C, C++, Java, C#
	s(`(?m)^\s*#include\s*[<"]|\bint main\s*\(`, "c cpp", 3),
	s(`\bstd::|\bcout\s*<<|\bcin\s*>>|\btemplate\s*<|\bnullptr\b|\busing namespace\b`, "cpp", 3),
	s(`\bprintf\(|\bscanf\(|\bmalloc\(|\bsizeof\(`, "c cpp", 2),
	s(`\b(int|float|double|char|long|bool|void)\s+\**\w+\s*[=;(,\[)]`, "c cpp java csharp", 2),
	s(`(?m)^\s*(public|private|protected)\s+(static\s+)?(final\s+)?[\w<>\[\]]+\s+\w+\s*\(`, "java csharp", 2),
	s(`\bSystem\.out\.print|\bimport java\.|\bpublic static void main\b|\bString\[\]`, "java", 3),
	s(`\bConsole\.Write|\busing System\b`, "csharp", 3),
	s(`(?m)^\s*(for|while|if)\s*\(.*\)\s*\{?\s*$`, cLike+" go", 1),
	s(`(?m);\s*$`, cLike, 1),
	s(`(?m)^\s*\}\s*$`, cLike+" go swift kotlin", 1),

	// JavaScript, TypeScript
	s(`\bconsole\.log\(|\bdocument\.\w|\brequire\(|===|!==`, "javascript typescript", 3),
	s(`(?m)^\s*const\s+\w+\s*=`, "javascript typescript", 2),
	s(`(?m)^\s*(let|var)\s+\w+\s*=`, "javascript typescript swift", 1),
	s(`\bfunction\s*\w*\s*\(`, "javascript typescript php", 2),
	s(`=>`, "javascript typescript csharp", 1),
	s(`:\s*(string|number|boolean|any)\b|\binterface\s+\w+\s*\{`, "typescript", 3),

	// Go, Rust, Swift, Kotlin
	s(`(?m)^package \w+\s*$|\bfmt\.\w+\(|(?m)^import \($|\berr != nil\b`, "go", 3),
	s(`:=`, "go", 2),
	s(`\bfunc\s+(\(\w+ \*?\w+\)\s*)?\w+\(`, "go swift", 2),
	s(`\bfn \w+|\blet mut\b|\bprintln!|\bimpl\b|\buse std::|&str\b|\bVec<`, "rust", 3),
	s(`\bguard let\b|\bimport (UIKit|SwiftUI|Foundation)\b`, "swift", 3),
	s(`\bfun \w+\(|\bval \w+\s*[=:]`, "kotlin", 3),

	// Ruby, PHP, Lua
	s(`\bputs\b|\.each do\b|\bdo \|\w+(, *\w+)*\||(?m)^\s*require ['"]`, "ruby", 3),
	s(`(?m)^\s*end\s*$`, "ruby lua elixir", 2),
	s(`<\?php|\$\w+\s*->|\bfunction \w+\(\$`, "php", 3),
	s(`\$\w+\s*=`, "php bash powershell perl", 1),
	s(`\blocal \w+\s*=|~=`, "lua", 2),

	// Shells, SQL, markup
	s(`(?m)^#!/bin/(ba|z)?sh|(?m)^\s*(fi|done|esac)\s*$|;\s*then\s*$`, "bash", 3),
	s(`(?m)^\s*\$ \w`, "bash", 3),
	s(`(?m)^\s*(sudo|apt|apt-get|brew|pip|pip3|npm|npx|yarn|cd|ls|mkdir|chmod|export|curl|wget|git|conda|go get|cargo)\s`, "bash", 3),
	s(`\becho\b`, "bash php", 1),
	s(`\b(Get|Set|New|Remove|Write)-[A-Z]\w+`, "powershell", 3),
	s(`(?i)\b(select\s+.+\s+from|insert\s+into|create\s+table|update\s+\w+\s+set|delete\s+from)\b`, "sql", 3),
	s(`(?i)<(div|span|html|body|head|p|a|ul|li|table|form|input|button|script|style|img|h[1-6])[\s>/]`, "html", 3),
	s(`(?m)^\s*[\w-]+\s*:\s*[^;{}()]+;\s*$`, "css", 2),
	s(`(?m)^\w+\s*::\s*\w`, "haskell", 3),
	s(`\bdefmodule\b|\|>`, "elixir", 3),
}

// The languages the signs above know.
var known = func() map[string]bool {
	m := map[string]bool{}
	for _, sg := range signs {
		for _, l := range sg.langs {
			m[l] = true
		}
	}
	return m
}()

// Scores adds up each language's signs in the code.
func Scores(code string) map[string]int {
	scores := map[string]int{}
	for _, sg := range signs {
		n := len(sg.re.FindAllStringIndex(code, 3))
		if n == 0 {
			continue
		}
		for _, l := range sg.langs {
			scores[l] += n * sg.w
		}
	}
	return scores
}

// Label turns the language a page labelled a block with ("py", "c++",
// "pycon", "console") into a language ID. It returns "output" for blocks
// labelled as program output, and "" when the label says nothing useful.
func Label(raw string) string {
	name := strings.ToLower(strings.TrimSpace(raw))
	switch name {
	case "", "none", "default", "text", "plaintext", "plain", "txt", "nohighlight", "auto", "code", "prettyprint":
		return ""
	case "output", "out", "result", "stdout":
		return "output"
	case "pycon", "ipython", "python2", "py3":
		return "python"
	case "console", "shell", "terminal", "shell-session", "cmd", "bat":
		return "bash"
	case "cxx", "cc", "hpp", "h":
		return "cpp"
	case "node", "mjs", "cjs":
		return "javascript"
	}
	if l, ok := lang.Lookup(name); ok {
		return l.ID
	}
	return "" // a name we don't know says nothing either way
}

// compatible reports whether code in other belongs in a target-language file.
func compatible(target, other string) bool {
	if target == other {
		return true
	}
	pair := target + "/" + other
	switch pair {
	case "cpp/c", "c/cpp", "typescript/javascript", "javascript/typescript",
		"bash/zsh", "zsh/bash", "bash/fish", "fish/bash":
		return true
	}
	return false
}

// Fits reports whether a block may be shown for a target-language question.
// label is what the page labelled the block, already passed through Label.
// It says no to things that aren't code (just numbers and brackets), to
// blocks labelled as another language, and to blocks that clearly look
// like another language. Short blocks with no clear signs pass.
func Fits(code, target, label string) bool {
	if !looksLikeCode(code) {
		return false
	}
	if target == "" {
		return true
	}
	if label != "" {
		return compatible(target, label)
	}
	if !known[target] {
		return true
	}
	mine, other := 0, 0
	for l, sc := range Scores(code) {
		if compatible(target, l) {
			mine = max(mine, sc)
		} else {
			other = max(other, sc)
		}
	}
	if other >= 3 && other > mine {
		return false // clearly another language
	}
	if mine == 0 && lines(code) >= 4 {
		return false // a longer block with no sign of the language: pseudocode, output or prose
	}
	if mine == 0 && other == 0 && !strings.ContainsAny(code, "=()[]{};<>") {
		return false // "Sorted array: 11 12 22": output, not code
	}
	return true
}

var wrapper = regexp.MustCompile(`(?is)^\s*<(div|span|code)\b[^>]*>(.*)</(div|span|code)>\s*$`)

// Unwrap removes a <div ...>...</div> that a page left around a whole code
// block as visible text (a broken page template). Code in markup languages
// is left alone, since there the tags are the code.
func Unwrap(code, target string) string {
	switch target {
	case "html", "xml", "vue", "svelte", "markdown", "javascript", "typescript", "php":
		return code
	}
	m := wrapper.FindStringSubmatch(code)
	if m == nil || !strings.EqualFold(m[1], m[3]) {
		return code
	}
	return strings.Trim(m[2], "\n")
}

// looksLikeCode is false for output such as "[11, 12, 22]": no letters at all.
func looksLikeCode(code string) bool {
	for _, r := range code {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || r > 0x7f {
			return true
		}
	}
	return false
}

func lines(code string) int {
	n := 0
	for _, l := range strings.Split(code, "\n") {
		if strings.TrimSpace(l) != "" {
			n++
		}
	}
	return n
}
