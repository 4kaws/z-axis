// Package snippet defines the result every source returns and every editor
// draws: a piece of code exactly as a person published it, with where it
// came from, who wrote it and its license.
package snippet

import (
	"fmt"
	"strings"

	"zaxis/internal/license"
)

type Snippet struct {
	ID     string `json:"id"`
	Source string `json:"source"` // "stackoverflow", "github"
	Title  string `json:"title"`
	Code   string `json:"code"` // verbatim; nothing in zaxis edits it
	// Paste is the code ready to put in a file, when that differs from
	// Code: a console session without its prompts, its output kept as
	// comments. Editors insert and copy Paste when it's set.
	Paste     string          `json:"paste,omitempty"`
	Language  string          `json:"language,omitempty"`
	URL       string          `json:"url"`
	Author    string          `json:"author,omitempty"`
	AuthorURL string          `json:"author_url,omitempty"`
	License   license.License `json:"license"`
	Votes     int             `json:"votes"` // answer score on Stack Overflow, stars on GitHub
	Accepted  bool            `json:"accepted,omitempty"`
	Part      int             `json:"part,omitempty"`  // this block's position in its answer, from 1
	Parts     int             `json:"parts,omitempty"` // number of code blocks in the answer
	Score     float64         `json:"score"`           // set by the engine's ranking
	// Attribution is a one-line credit without comment markers; editors wrap
	// it in the buffer's comment syntax when inserting the code.
	Attribution string `json:"attribution"`
	// CreditRequired is false for free-to-use code (public domain and
	// permissive licenses), so editors can insert it without a credit line.
	CreditRequired bool `json:"credit_required"`

	// Tags are the question's tags on Stack Overflow.
	Tags []string `json:"tags,omitempty"`

	// TextBefore and TextAfter are the author's own words just before and
	// after the code in the answer or page, as plain text (inline code in
	// backticks, paragraphs on their own lines), shortened to a few
	// sentences. They help you tell why the code works; they're never inserted.
	TextBefore string `json:"text_before,omitempty"`
	TextAfter  string `json:"text_after,omitempty"`

	// Rank is the result's position in its source's own relevance order.
	Rank int `json:"-"`
}

// Credit returns the one-line credit for the snippet.
func (s Snippet) Credit() string {
	var b strings.Builder
	b.WriteString("Source: ")
	b.WriteString(s.URL)
	if s.Author != "" {
		fmt.Fprintf(&b, " by %s", s.Author)
	}
	fmt.Fprintf(&b, " (license: %s)", s.License.Short())
	return b.String()
}
