// Package query turns a question typed in plain words into search keywords,
// and scores how well a title or a piece of code matches them.
package query

import (
	"strings"
	"unicode"
)

var stopwords = map[string]bool{
	"a": true, "an": true, "the": true, "and": true,
	"how": true, "do": true, "does": true, "did": true, "can": true, "could": true,
	"should": true, "would": true, "i": true, "you": true, "we": true, "my": true, "me": true,
	"it": true, "its": true, "is": true, "are": true, "be": true,
	"to": true, "in": true, "on": true, "of": true, "for": true, "with": true, "from": true, "into": true, "by": true,
	"what": true, "what's": true, "whats": true, "which": true, "way": true, "ways": true, "best": true,
	"using": true, "please": true, "there": true, "any": true, "some": true,
}

// Keywords lowercases q and drops filler words, repeats, and the words in
// skip (usually the language's names, which sources receive separately).
// Code-like tokens such as "std::vector" or "[::-1]" stay whole. If nothing
// is left, it returns the question's words unchanged.
func Keywords(q string, skip []string) []string {
	drop := make(map[string]bool, len(skip))
	for _, w := range skip {
		drop[strings.ToLower(w)] = true
	}
	var out []string
	for _, field := range strings.Fields(q) {
		w := strings.ToLower(strings.Trim(field, `?!.,;:"'()`))
		if w == "" || stopwords[w] || drop[w] {
			continue
		}
		drop[w] = true // keep the first of any repeat ("line by line")
		out = append(out, w)
	}
	if len(out) == 0 {
		return strings.Fields(q)
	}
	return out
}

// Words splits text into lower-case words at punctuation, spaces and
// camelCase boundaries: "bufio.NewScanner(f)" gives bufio, new, scanner, f.
// "c++" and "c#" stay whole.
func Words(text string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	runes := []rune(text)
	for i, r := range runes {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if unicode.IsUpper(r) && len(cur) > 0 && unicode.IsLower(cur[len(cur)-1]) {
				flush()
			}
			cur = append(cur, r)
		case (r == '+' || r == '#') && len(cur) > 0 && (i+1 == len(runes) || !unicode.IsLetter(runes[i+1])):
			cur = append(cur, r)
		default:
			flush()
		}
	}
	flush()
	return words
}

// SameWord reports whether a and b are forms of the same word: equal, one a
// prefix of the other of at least 3 letters (int, integer), or sharing the
// first 5 letters (reversing, reverse).
func SameWord(a, b string) bool {
	if a == b {
		return true
	}
	short, long := a, b
	if len(short) > len(long) {
		short, long = long, short
	}
	if len(short) >= 3 && strings.HasPrefix(long, short) {
		return true
	}
	n := 0
	for n < len(short) && short[n] == long[n] {
		n++
	}
	return n >= 5
}

// Match scores how well text matches the keywords, from 0 to 1. A third of
// the score is how many keywords appear in text; two thirds is how many
// appear in the same order as in the question, so for "int to string" the
// title "convert int to String" clearly beats "convert String to int".
func Match(keywords []string, text string) float64 {
	var want []string
	for _, k := range keywords {
		want = append(want, Words(k)...)
	}
	if len(want) == 0 {
		return 0
	}
	have := Words(text)
	found := 0
	for _, k := range want {
		for _, w := range have {
			if SameWord(k, w) {
				found++
				break
			}
		}
	}
	return float64(found+2*inOrder(want, have)) / float64(3*len(want))
}

// inOrder is the length of the longest run of want that appears in have in
// the same order, not necessarily side by side.
func inOrder(want, have []string) int {
	prev := make([]int, len(have)+1)
	cur := make([]int, len(have)+1)
	for _, k := range want {
		for j, w := range have {
			switch {
			case SameWord(k, w):
				cur[j+1] = prev[j] + 1
			case prev[j+1] >= cur[j]:
				cur[j+1] = prev[j+1]
			default:
				cur[j+1] = cur[j]
			}
		}
		prev, cur = cur, prev
	}
	return prev[len(have)]
}
