// Package source defines a code source: something that turns a question
// into snippets people published, each with its origin and license.
package source

import (
	"context"

	"zaxis/internal/codectx"
	"zaxis/internal/lang"
	"zaxis/internal/snippet"
)

type Query struct {
	Text     string          // the question as typed
	Keywords []string        // Text without filler words or the language's name
	Lang     lang.Lang       // Tag and GitHub are empty when the language is unknown
	Context  codectx.Context // what the code around the cursor says, if the editor sent it
}

type Source interface {
	Name() string
	// Search returns snippets in the source's own relevance order, with
	// Rank set. It must return code exactly as published.
	Search(ctx context.Context, q Query) ([]snippet.Snippet, error)
}
