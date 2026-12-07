package query

import (
	"reflect"
	"testing"

	"zaxis/internal/lang"
)

func TestKeywords(t *testing.T) {
	py, _ := lang.Lookup("python")
	cpp, _ := lang.Lookup("cpp")
	cases := []struct {
		q    string
		skip []string
		want []string
	}{
		{"How do I reverse a list in Python?", py.Words(), []string{"reverse", "list"}},
		{"what's the best way to sort a std::vector in c++", cpp.Words(), []string{"sort", "std::vector"}},
		{"xs[::-1] vs reversed()", py.Words(), []string{"xs[::-1]", "vs", "reversed"}},
		{"read a file line by line", nil, []string{"read", "file", "line"}},
		{"how to do it", nil, []string{"how", "to", "do", "it"}},
	}
	for _, c := range cases {
		if got := Keywords(c.q, c.skip); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Keywords(%q) = %q, want %q", c.q, got, c.want)
		}
	}
}

func TestWords(t *testing.T) {
	cases := map[string][]string{
		"bufio.NewScanner(f)":             {"bufio", "new", "scanner", "f"},
		"How to read a file line-by-line": {"how", "to", "read", "a", "file", "line", "by", "line"},
		"Split a string in C++ or C#?":    {"split", "a", "string", "in", "c++", "or", "c#"},
		"Integer.toString(i)":             {"integer", "to", "string", "i"},
		"x+y":                             {"x", "y"},
	}
	for in, want := range cases {
		if got := Words(in); !reflect.DeepEqual(got, want) {
			t.Errorf("Words(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSameWord(t *testing.T) {
	yes := [][2]string{{"reverse", "reversed"}, {"reversing", "reverse"}, {"int", "integer"},
		{"dictionary", "dictionaries"}, {"dict", "dictionary"}, {"list", "lists"}, {"files", "file"}}
	no := [][2]string{{"reverse", "traverse"}, {"go", "gob"}, {"list", "last"}, {"string", "strong"}}
	for _, p := range yes {
		if !SameWord(p[0], p[1]) {
			t.Errorf("SameWord(%q, %q) = false", p[0], p[1])
		}
	}
	for _, p := range no {
		if SameWord(p[0], p[1]) {
			t.Errorf("SameWord(%q, %q) = true", p[0], p[1])
		}
	}
}

func TestMatch(t *testing.T) {
	kw := []string{"convert", "int", "string"}
	right := Match(kw, "How do I convert from int to String?")
	reversed := Match(kw, "How do I convert a String to an int in Java?")
	partial := Match(kw, "Convert hex string to bytes")
	none := Match(kw, "Getting key with maximum value in dictionary?")
	if right != 1 {
		t.Errorf("exact match = %v, want 1", right)
	}
	if !(right > reversed && reversed > partial && partial > none) {
		t.Errorf("want right > reversed > partial > none, got %v %v %v %v", right, reversed, partial, none)
	}
	if none != 0 {
		t.Errorf("no shared words = %v, want 0", none)
	}

	rev := []string{"reverse", "list"}
	if a, b := Match(rev, "How do I reverse a list or loop over it backwards?"), Match(rev, "How do I reverse a string in Python?"); a <= b {
		t.Errorf("reverse a list (%v) should beat reverse a string (%v)", a, b)
	}
	if got := Match(nil, "anything"); got != 0 {
		t.Errorf("no keywords = %v", got)
	}
}
