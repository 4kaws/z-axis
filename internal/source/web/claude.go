package web

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"zaxis/internal/source"
)

// DefaultModel is the Claude model that searches the web.
const DefaultModel = "claude-opus-5-5"

// ClaudeFinder asks Claude, using its web search tool, which pages hold
// code that answers the question. Claude never writes the code: it only
// names pages, and Source downloads them and copies the code out.
type ClaudeFinder struct {
	Client   anthropic.Client
	Model    string // DefaultModel if empty
	Effort   string // "low" (default) to "max"; low keeps the editor waiting less
	Searches int    // web searches Claude may run (default 3)
}

const instructions = `Find web pages that show working example code answering this programming question.

Question: %s
Language: %s

Search the web, trying a couple of phrasings. Prefer official documentation, well-known tutorials and blog posts, and project READMEs that show the code on the page itself. Skip Stack Overflow and GitHub, which are searched separately, and skip videos, paywalled pages and pages that are mostly ads.

Reply with up to 6 page URLs, best first, one per line, and nothing else. Do not write any code.`

var urlPattern = regexp.MustCompile(`https?://[^\s<>()"'\]\[]+`)

func (f *ClaudeFinder) Find(ctx context.Context, q source.Query) ([]Page, error) {
	lang := q.Lang.ID
	if lang == "" {
		lang = "any"
	}
	model := f.Model
	if model == "" {
		model = DefaultModel
	}
	effort := anthropic.BetaOutputConfigEffort(f.Effort)
	if effort == "" {
		effort = anthropic.BetaOutputConfigEffortLow
	}
	searches := int64(f.Searches)
	if searches <= 0 {
		searches = 3
	}

	params := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(model),
		MaxTokens: 16000,
		Messages: []anthropic.BetaMessageParam{
			anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(fmt.Sprintf(instructions, q.Text, lang))),
		},
		Tools: []anthropic.BetaToolUnionParam{
			{OfWebSearchTool20260209: &anthropic.BetaWebSearchTool20260209Param{MaxUses: anthropic.Int(searches)}},
		},
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: effort},
		// If a safety classifier declines the request, let the API retry it
		// on a suitable fallback model instead of failing the search.
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
	}

	var named, searched []Page
	titles := map[string]string{}
	for turn := 0; turn < 4; turn++ {
		resp, err := f.Client.Beta.Messages.New(ctx, params)
		if err != nil {
			return nil, err
		}
		for _, block := range resp.Content {
			switch b := block.AsAny().(type) {
			case anthropic.BetaTextBlock:
				for _, u := range urlPattern.FindAllString(b.Text, -1) {
					named = append(named, Page{URL: strings.TrimRight(u, ".,;:!?")})
				}
			case anthropic.BetaWebSearchToolResultBlock:
				for _, r := range b.Content.OfBetaWebSearchResultBlockArray {
					searched = append(searched, Page{URL: r.URL, Title: r.Title})
					titles[r.URL] = r.Title
				}
			}
		}
		switch resp.StopReason {
		case anthropic.BetaStopReasonPauseTurn:
			// The server paused a long tool turn; send it back to resume.
			params.Messages = append(params.Messages, resp.ToParam())
			continue
		case anthropic.BetaStopReasonRefusal:
			if len(named)+len(searched) == 0 {
				return nil, errors.New("claude declined this search")
			}
		}
		break
	}

	// Claude's own picks first, then the rest of what its searches found.
	pages := append(named, searched...)
	for i := range pages {
		if pages[i].Title == "" {
			pages[i].Title = titles[pages[i].URL]
		}
	}
	return pages, nil
}
