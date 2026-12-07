// Package lang maps the language names editors use (Neovim filetypes,
// VS Code language ids, Emacs major modes) to the names each source uses.
package lang

import "strings"

// Lang is one programming language.
type Lang struct {
	ID     string // canonical id, close to Neovim's filetype: "python", "cpp"
	Tag    string // Stack Overflow tag: "python", "c++"
	GitHub string // GitHub linguist name: "Python", "C++"
}

var langs = []Lang{
	{"python", "python", "Python"},
	{"javascript", "javascript", "JavaScript"},
	{"typescript", "typescript", "TypeScript"},
	{"go", "go", "Go"},
	{"rust", "rust", "Rust"},
	{"c", "c", "C"},
	{"cpp", "c++", "C++"},
	{"csharp", "c#", "C#"},
	{"java", "java", "Java"},
	{"kotlin", "kotlin", "Kotlin"},
	{"swift", "swift", "Swift"},
	{"lua", "lua", "Lua"},
	{"bash", "bash", "Shell"},
	{"zsh", "zsh", "Shell"},
	{"fish", "fish", "fish"},
	{"powershell", "powershell", "PowerShell"},
	{"ruby", "ruby", "Ruby"},
	{"php", "php", "PHP"},
	{"haskell", "haskell", "Haskell"},
	{"elixir", "elixir", "Elixir"},
	{"erlang", "erlang", "Erlang"},
	{"ocaml", "ocaml", "OCaml"},
	{"zig", "zig", "Zig"},
	{"odin", "odin", "Odin"},
	{"nim", "nim", "Nim"},
	{"sql", "sql", "SQL"},
	{"html", "html", "HTML"},
	{"css", "css", "CSS"},
	{"scss", "sass", "SCSS"},
	{"vim", "vim", "Vim Script"},
	{"elisp", "elisp", "Emacs Lisp"},
	{"r", "r", "R"},
	{"julia", "julia", "Julia"},
	{"dart", "dart", "Dart"},
	{"scala", "scala", "Scala"},
	{"clojure", "clojure", "Clojure"},
	{"perl", "perl", "Perl"},
	{"nix", "nix", "Nix"},
	{"dockerfile", "dockerfile", "Dockerfile"},
	{"yaml", "yaml", "YAML"},
	{"json", "json", "JSON"},
	{"makefile", "makefile", "Makefile"},
	{"cmake", "cmake", "CMake"},
}

// aliases maps other editors' names (and common short names) to an ID.
var aliases = map[string]string{
	"py":               "python",
	"python3":          "python",
	"js":               "javascript",
	"jsx":              "javascript",
	"javascriptreact":  "javascript",
	"ts":               "typescript",
	"tsx":              "typescript",
	"typescriptreact":  "typescript",
	"golang":           "go",
	"rs":               "rust",
	"c++":              "cpp",
	"cs":               "csharp",
	"c#":               "csharp",
	"kt":               "kotlin",
	"sh":               "bash",
	"shellscript":      "bash",
	"ps1":              "powershell",
	"pwsh":             "powershell",
	"rb":               "ruby",
	"vimscript":        "vim",
	"emacs-lisp":       "elisp",
	"lisp-interaction": "elisp",
	"make":             "makefile",
	"yml":              "yaml",
	"docker":           "dockerfile",
}

var byID = func() map[string]Lang {
	m := make(map[string]Lang, len(langs))
	for _, l := range langs {
		m[l.ID] = l
	}
	return m
}()

// Lookup finds a language by an editor's name for it: a Neovim filetype
// ("python"), a VS Code language id ("typescriptreact") or an Emacs mode
// ("python-ts-mode"). For an unknown name it returns Lang{ID: name}, false.
func Lookup(name string) (Lang, bool) {
	id := strings.ToLower(strings.TrimSpace(name))
	if id == "" {
		return Lang{}, false
	}
	id = strings.TrimSuffix(id, "-mode")
	id = strings.TrimSuffix(id, "-ts")
	if a, ok := aliases[id]; ok {
		id = a
	}
	if l, ok := byID[id]; ok {
		return l, true
	}
	return Lang{ID: id}, false
}

// Words are the words someone might type to name this language in a
// question ("in python"). Sources get the language separately, so these
// are dropped from search keywords.
func (l Lang) Words() []string {
	if l.ID == "" {
		return nil
	}
	words := []string{l.ID}
	if l.Tag != "" {
		words = append(words, l.Tag)
	}
	if l.GitHub != "" {
		words = append(words, strings.ToLower(l.GitHub))
	}
	for alias, id := range aliases {
		if id == l.ID {
			words = append(words, alias)
		}
	}
	return words
}
