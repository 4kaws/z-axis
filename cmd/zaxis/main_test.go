package main

import (
	"flag"
	"io"
	"reflect"
	"testing"
)

func TestParseInterspersed(t *testing.T) {
	cases := []struct {
		args   []string
		words  []string
		lang   string
		asJSON bool
	}{
		{[]string{"reverse", "a", "list"}, []string{"reverse", "a", "list"}, "", false},
		{[]string{"--lang", "python", "reverse", "list", "--json"}, []string{"reverse", "list"}, "python", true},
		{[]string{"reverse", "--lang=go", "list"}, []string{"reverse", "list"}, "go", false},
		{[]string{"--json", "--", "-1", "--lang"}, []string{"-1", "--lang"}, "", true},
		{[]string{"--lang", "lua", "--", "how to split a string"}, []string{"how to split a string"}, "lua", false},
	}
	for _, c := range cases {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		lang := fs.String("lang", "", "")
		asJSON := fs.Bool("json", false, "")
		words, err := parseInterspersed(fs, c.args)
		if err != nil {
			t.Fatalf("%q: %v", c.args, err)
		}
		if !reflect.DeepEqual(words, c.words) || *lang != c.lang || *asJSON != c.asJSON {
			t.Errorf("%q: words %q lang %q json %v", c.args, words, *lang, *asJSON)
		}
	}
}
