// Package stackoverflow searches Stack Overflow through the Stack Exchange
// API and returns the code blocks of the best answers.
package stackoverflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"zaxis/internal/codelang"
	"zaxis/internal/htmlcode"
	"zaxis/internal/httpcache"
	"zaxis/internal/license"
	"zaxis/internal/query"
	"zaxis/internal/snippet"
	"zaxis/internal/source"
)

const DefaultBaseURL = "https://api.stackexchange.com/2.3"

type Source struct {
	Client             *httpcache.Client
	BaseURL            string // DefaultBaseURL if empty
	Key                string // optional app key; raises the daily quota from 300 to 10,000
	Questions          int    // questions to read answers from (default 8)
	AnswersPerQuestion int    // answers to take from each question (default 2, plus the accepted one)
	BlocksPerAnswer    int    // code blocks to take from each answer (default 3)
	MaxLines           int    // skip code blocks longer than this (default 80)
}

func (s *Source) Name() string { return "stackoverflow" }

type question struct {
	QuestionID  int      `json:"question_id"`
	Title       string   `json:"title"`
	Score       int      `json:"score"`
	AnswerCount int      `json:"answer_count"`
	Tags        []string `json:"tags"`
}

type answer struct {
	AnswerID       int    `json:"answer_id"`
	QuestionID     int    `json:"question_id"`
	Score          int    `json:"score"`
	IsAccepted     bool   `json:"is_accepted"`
	CreationDate   int64  `json:"creation_date"`
	ContentLicense string `json:"content_license"`
	Body           string `json:"body"`
	Owner          struct {
		DisplayName string `json:"display_name"`
		Link        string `json:"link"`
	} `json:"owner"`
}

type page[T any] struct {
	Items []T `json:"items"`
}

func (s *Source) Search(ctx context.Context, q source.Query) ([]snippet.Snippet, error) {
	questions, err := s.candidates(ctx, q)
	if err != nil || len(questions) == 0 {
		return nil, err
	}

	ids := make([]string, len(questions))
	for i, qu := range questions {
		ids[i] = strconv.Itoa(qu.QuestionID)
	}
	params := url.Values{
		"order":    {"desc"},
		"sort":     {"votes"},
		"site":     {"stackoverflow"},
		"filter":   {"withbody"},
		"pagesize": {"100"},
	}
	var answers page[answer]
	if err := s.get(ctx, "/questions/"+strings.Join(ids, ";")+"/answers", params, &answers); err != nil {
		return nil, err
	}
	byQuestion := map[int][]answer{}
	for _, a := range answers.Items {
		byQuestion[a.QuestionID] = append(byQuestion[a.QuestionID], a)
	}

	var out []snippet.Snippet
	for rank, qu := range questions {
		for _, a := range pick(byQuestion[qu.QuestionID], orDefault(s.AnswersPerQuestion, 2)) {
			blocks := htmlcode.LabeledBlocks(a.Body, orDefault(s.MaxLines, 80))
			kept := 0
			for i, b := range blocks {
				if kept >= orDefault(s.BlocksPerAnswer, 3) {
					break
				}
				// Answers also hold output, shell commands and other
				// languages; keep the code in the language asked about.
				if !codelang.Fits(b.Code, q.Lang.ID, codelang.Label(b.Label)) {
					continue
				}
				kept++
				code := b.Code
				out = append(out, snippet.Snippet{
					ID:         fmt.Sprintf("so:%d:%d", a.AnswerID, i+1),
					Source:     s.Name(),
					Title:      html.UnescapeString(qu.Title),
					Code:       code,
					Language:   q.Lang.ID,
					URL:        fmt.Sprintf("https://stackoverflow.com/a/%d", a.AnswerID),
					Author:     html.UnescapeString(a.Owner.DisplayName),
					AuthorURL:  a.Owner.Link,
					License:    answerLicense(a),
					Tags:       qu.Tags,
					TextBefore: b.Before,
					TextAfter:  b.After,
					Votes:      a.Score,
					Accepted:   a.IsAccepted,
					Part:       i + 1,
					Parts:      len(blocks),
					Rank:       rank,
				})
			}
		}
	}
	return out, nil
}

// candidates finds questions two ways and keeps those whose titles best
// match. /similar compares titles with the question as typed, so it gets
// details like "int to string" vs "string to int" right but also returns
// unpopular duplicates; /search/advanced finds the popular, canonical
// questions about the keywords but matches loosely. Together, ranked by
// title match and then votes, they give the best of both.
func (s *Source) candidates(ctx context.Context, q source.Query) ([]question, error) {
	common := func() url.Values {
		v := url.Values{"order": {"desc"}, "sort": {"relevance"}, "site": {"stackoverflow"}, "pagesize": {"15"}}
		if q.Lang.Tag != "" {
			v.Set("tagged", q.Lang.Tag)
		}
		return v
	}
	similar := common()
	similar.Set("title", q.Text)
	keyword := common()
	keyword.Set("q", strings.Join(q.Keywords, " "))
	keyword.Set("answers", "1")

	calls := []struct {
		path   string
		params url.Values
	}{{"/similar", similar}, {"/search/advanced", keyword}}
	// When the code around the cursor uses a library, also look among that
	// library's questions: "remove duplicates" in a pandas file means rows.
	focus := q.Context.FocusLibrary()
	if focus != nil && q.Lang.Tag != "" && focus.Tag != q.Lang.Tag {
		lib := common()
		lib.Set("tagged", q.Lang.Tag+";"+focus.Tag)
		lib.Set("q", strings.Join(q.Keywords, " "))
		lib.Set("answers", "1")
		calls = append(calls, struct {
			path   string
			params url.Values
		}{"/search/advanced", lib})
	}
	lists := make([]page[question], len(calls))
	errs := make([]error, len(calls))
	var wg sync.WaitGroup
	for i, c := range calls {
		wg.Add(1)
		go func(i int, path string, params url.Values) {
			defer wg.Done()
			errs[i] = s.get(ctx, path, params, &lists[i])
		}(i, c.path, c.params)
	}
	wg.Wait()
	if errs[0] != nil && errs[1] != nil {
		return nil, errs[1]
	}
	if len(lists) > 2 && errs[2] != nil {
		lists[2] = page[question]{} // an unknown tag just finds nothing
	}

	type candidate struct {
		question
		pos   int // best position in either list
		score float64
	}
	var merged []*candidate
	byID := map[int]*candidate{}
	for _, list := range lists {
		for pos, qu := range list.Items {
			if qu.AnswerCount == 0 {
				continue
			}
			if c, ok := byID[qu.QuestionID]; ok {
				c.pos = min(c.pos, pos)
				continue
			}
			c := &candidate{question: qu, pos: pos}
			byID[qu.QuestionID] = c
			merged = append(merged, c)
		}
	}
	for _, c := range merged {
		c.score = 12*query.Match(q.Keywords, html.UnescapeString(c.Title)) +
			0.5*math.Log1p(math.Max(0, float64(c.Score))) +
			2/float64(1+c.pos)
		if focus != nil && slices.Contains(c.Tags, focus.Tag) {
			c.score += 4 // about the library the code uses, but less than half a title match
		}
	}
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].score > merged[j].score })

	n := min(len(merged), orDefault(s.Questions, 8))
	out := make([]question, n)
	for i := range out {
		out[i] = merged[i].question
	}
	return out, nil
}

// pick takes the n highest-voted answers (they arrive sorted by votes) and
// the accepted answer if it isn't among them.
func pick(answers []answer, n int) []answer {
	if len(answers) <= n {
		return answers
	}
	out := append([]answer(nil), answers[:n]...)
	for _, a := range answers[n:] {
		if a.IsAccepted {
			out = append(out, a)
		}
	}
	return out
}

// Stack Overflow's license depends on when the post was made. Newer API
// responses say so in content_license; this covers ones that don't.
func answerLicense(a answer) license.License {
	if a.ContentLicense != "" {
		return license.FromStackExchange(a.ContentLicense)
	}
	created := time.Unix(a.CreationDate, 0)
	switch {
	case a.CreationDate != 0 && created.Before(time.Date(2011, 4, 8, 0, 0, 0, 0, time.UTC)):
		return license.FromStackExchange("CC BY-SA 2.5")
	case a.CreationDate != 0 && created.Before(time.Date(2018, 5, 2, 0, 0, 0, 0, time.UTC)):
		return license.FromStackExchange("CC BY-SA 3.0")
	}
	return license.FromStackExchange("CC BY-SA 4.0")
}

func (s *Source) get(ctx context.Context, path string, params url.Values, v any) error {
	base := s.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	cacheKey := base + path + "?" + params.Encode() // before the key is added
	if s.Key != "" {
		params.Set("key", s.Key)
	}
	client := s.Client
	if client == nil {
		client = &httpcache.Client{}
	}
	resp, err := client.Get(ctx, base+path+"?"+params.Encode(), nil, cacheKey)
	if err != nil {
		return err
	}
	var apiErr struct {
		ID      int    `json:"error_id"`
		Name    string `json:"error_name"`
		Message string `json:"error_message"`
	}
	_ = json.Unmarshal(resp.Body, &apiErr)
	if apiErr.ID != 0 {
		msg := fmt.Sprintf("stack exchange api: %s: %s", apiErr.Name, apiErr.Message)
		if apiErr.Name == "throttle_violation" {
			msg += " (daily quota used up; set ZAXIS_STACKEXCHANGE_KEY for a higher one)"
		}
		return errors.New(msg)
	}
	if resp.Status != http.StatusOK {
		return fmt.Errorf("stack exchange api: HTTP %d", resp.Status)
	}
	if err := json.Unmarshal(resp.Body, v); err != nil {
		return fmt.Errorf("stack exchange api: unreadable response: %w", err)
	}
	return nil
}

func orDefault(n, def int) int {
	if n > 0 {
		return n
	}
	return def
}
