package engine

import (
	"context"
	"errors"
	"testing"

	"zaxis/internal/codectx"
	"zaxis/internal/lang"
	"zaxis/internal/license"
	"zaxis/internal/snippet"
	"zaxis/internal/source"
)

type fake struct {
	name     string
	snippets []snippet.Snippet
	err      error
}

func (f fake) Name() string { return f.name }
func (f fake) Search(context.Context, source.Query) ([]snippet.Snippet, error) {
	return f.snippets, f.err
}

func TestSearch(t *testing.T) {
	cc := license.FromStackExchange("CC BY-SA 4.0")
	mit := license.FromSPDX("MIT", "")
	so := fake{name: "stackoverflow", snippets: []snippet.Snippet{
		{ID: "a", Source: "stackoverflow", Code: "xs[::-1]", URL: "https://stackoverflow.com/a/1", Author: "ann", License: cc, Votes: 1500, Accepted: true, Rank: 0},
		{ID: "b", Source: "stackoverflow", Code: "xs.reverse()", URL: "https://stackoverflow.com/a/2", License: cc, Votes: 10, Rank: 1},
	}}
	gh := fake{name: "github", snippets: []snippet.Snippet{
		{ID: "c", Source: "github", Code: "xs[ :: -1 ]", License: mit, Votes: 5, Rank: 0},    // not a duplicate: differs inside tokens
		{ID: "d", Source: "github", Code: "xs.reverse()  ", License: mit, Votes: 0, Rank: 3}, // duplicate of b, scores lower
	}}
	broken := fake{name: "broken", err: errors.New("down")}

	e := &Engine{Sources: []source.Source{so, gh, broken}}
	res := e.Search(context.Background(), source.Query{Text: "reverse a list"}, Options{})

	if len(res.Errors) != 1 || res.Errors[0].Source != "broken" {
		t.Errorf("errors = %+v", res.Errors)
	}
	ids := idsOf(res.Snippets)
	if len(ids) != 3 || ids[0] != "a" {
		t.Fatalf("ids = %v, want 3 results with the accepted, high-voted answer first", ids)
	}
	for _, s := range res.Snippets {
		if s.ID == "d" {
			t.Error("duplicate code should have been dropped")
		}
		if s.Attribution == "" {
			t.Errorf("%s has no attribution", s.ID)
		}
	}
	if got := res.Snippets[0].Attribution; got != "Source: https://stackoverflow.com/a/1 by ann (license: CC-BY-SA-4.0)" {
		t.Errorf("attribution = %q", got)
	}

	permissive, _ := license.ParseFilter("permissive")
	res = e.Search(context.Background(), source.Query{}, Options{License: permissive, Limit: 1})
	if ids := idsOf(res.Snippets); len(ids) != 1 || ids[0] != "c" {
		t.Errorf("permissive, limit 1: ids = %v, want [c]", ids)
	}
}

func TestTitleMatchBeatsVotes(t *testing.T) {
	kw := []string{"convert", "int", "string"}
	popular := snippet.Snippet{Source: "stackoverflow", Title: "How do I convert a String to an int in Java?", Code: "Integer.parseInt(s)", Votes: 4583, Accepted: true, Rank: 1}
	right := snippet.Snippet{Source: "stackoverflow", Title: "How do I convert from int to String?", Code: "String.valueOf(i)", Votes: 983, Accepted: true}
	if Score(right, kw) <= Score(popular, kw) {
		t.Errorf("the question asked (%v) should beat a more popular one in the other direction (%v)", Score(right, kw), Score(popular, kw))
	}
	later := right
	later.Part, later.Parts = 4, 6
	if Score(later, kw) >= Score(right, kw) {
		t.Error("later blocks of an answer should rank below its first")
	}
}

func TestContextBoost(t *testing.T) {
	ctx := codectx.Read("import pandas as pd\n\ndef clean_sales(df):\n    df = pd.read_csv(p)\n", 4, "python")
	kw := []string{"remove", "duplicates"}
	rows := snippet.Snippet{Source: "stackoverflow", Title: "Remove duplicates by columns", Tags: []string{"python", "pandas"}, Code: "df.drop_duplicates()", Votes: 50}
	list := snippet.Snippet{Source: "stackoverflow", Title: "Removing duplicates in lists", Tags: []string{"python", "list"}, Code: "list(set(t))", Votes: 2000}
	if ContextBoost(rows, ctx) != 3 || ContextBoost(list, ctx) != 0 {
		t.Errorf("boosts: pandas %v, list %v", ContextBoost(rows, ctx), ContextBoost(list, ctx))
	}
	if Score(rows, kw)+ContextBoost(rows, ctx) <= Score(list, kw)+ContextBoost(list, ctx) {
		t.Error("in a pandas file, the pandas answer should come first")
	}
	// Without the context the popular list answer wins, as before.
	if Score(rows, kw) >= Score(list, kw) {
		t.Error("without context, votes decide between equal titles")
	}
	sales := snippet.Snippet{Title: "Clean up sales figures"}
	if ContextBoost(sales, ctx) <= 0 {
		t.Error("a title like the function's name should get a little lift")
	}
}

func TestEmptyResultIsNotNil(t *testing.T) {
	res := (&Engine{}).Search(context.Background(), source.Query{}, Options{})
	if res.Snippets == nil {
		t.Error("Snippets must be [] in JSON, not null")
	}
}

func idsOf(s []snippet.Snippet) []string {
	ids := make([]string, len(s))
	for i := range s {
		ids[i] = s[i].ID
	}
	return ids
}

func TestConsoleSessionsGetAPasteableCopy(t *testing.T) {
	cc := license.FromStackExchange("CC BY-SA 4.0")
	so := fake{name: "stackoverflow", snippets: []snippet.Snippet{
		{ID: "a", Source: "stackoverflow", Code: ">>> xs = [1, 2]\n>>> xs[::-1]\n[2, 1]", License: cc},
		{ID: "b", Source: "stackoverflow", Code: "xs.reverse()", License: cc},
	}}
	q := source.Query{Text: "reverse a list", Lang: lang.Lang{ID: "python"}}
	res := (&Engine{Sources: []source.Source{so}}).Search(context.Background(), q, Options{})
	got := map[string]snippet.Snippet{}
	for _, s := range res.Snippets {
		got[s.ID] = s
	}
	if s := got["a"]; s.Paste != "xs = [1, 2]\nxs[::-1]\n# [2, 1]" || s.Code != ">>> xs = [1, 2]\n>>> xs[::-1]\n[2, 1]" {
		t.Errorf("console session: code %q, paste %q", s.Code, s.Paste)
	}
	if s := got["b"]; s.Paste != "" {
		t.Errorf("plain code got a paste copy: %q", s.Paste)
	}
}
