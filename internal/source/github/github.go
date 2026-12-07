// Package github searches code on GitHub and attaches each repository's
// license, so results can be filtered by what you may reuse.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"zaxis/internal/httpcache"
	"zaxis/internal/license"
	"zaxis/internal/snippet"
	"zaxis/internal/source"
)

const DefaultBaseURL = "https://api.github.com"

// ErrNoToken is returned when no token is set: GitHub's code search API
// only answers authenticated requests.
var ErrNoToken = errors.New("set GITHUB_TOKEN to search GitHub; its code search API needs a token")

type Source struct {
	Client  *httpcache.Client
	BaseURL string // DefaultBaseURL if empty
	Token   string
	Results int // default 10
}

func (s *Source) Name() string { return "github" }

type searchResult struct {
	Items []struct {
		Path       string `json:"path"`
		HTMLURL    string `json:"html_url"`
		Repository struct {
			FullName string `json:"full_name"`
			Owner    struct {
				Login   string `json:"login"`
				HTMLURL string `json:"html_url"`
			} `json:"owner"`
		} `json:"repository"`
		TextMatches []struct {
			Property string `json:"property"`
			Fragment string `json:"fragment"`
		} `json:"text_matches"`
	} `json:"items"`
}

type repo struct {
	Stars   int `json:"stargazers_count"`
	License *struct {
		SPDXID string `json:"spdx_id"`
		Name   string `json:"name"`
	} `json:"license"`
}

type repoInfo struct {
	license license.License
	stars   int
}

func (s *Source) Search(ctx context.Context, q source.Query) ([]snippet.Snippet, error) {
	if s.Token == "" {
		return nil, ErrNoToken
	}
	terms := strings.Join(q.Keywords, " ")
	if q.Lang.GitHub != "" {
		terms += fmt.Sprintf(" language:%q", q.Lang.GitHub)
	}
	params := url.Values{"q": {terms}, "per_page": {strconv.Itoa(s.results())}}
	var found searchResult
	if err := s.get(ctx, "/search/code?"+params.Encode(), &found); err != nil {
		return nil, err
	}

	repos := s.repos(ctx, found)
	var out []snippet.Snippet
	for rank, it := range found.Items {
		code := fragment(it.TextMatches)
		if code == "" {
			continue
		}
		info := repos[it.Repository.FullName]
		out = append(out, snippet.Snippet{
			ID:        "gh:" + it.Repository.FullName + "/" + it.Path,
			Source:    s.Name(),
			Title:     it.Repository.FullName + ": " + it.Path,
			Code:      code,
			Language:  q.Lang.ID,
			URL:       it.HTMLURL,
			Author:    it.Repository.Owner.Login,
			AuthorURL: it.Repository.Owner.HTMLURL,
			License:   info.license,
			Votes:     info.stars,
			Rank:      rank,
		})
	}
	return out, nil
}

// repos looks up each repository's license and stars once, in parallel.
// A repository that can't be looked up gets an unknown license.
func (s *Source) repos(ctx context.Context, found searchResult) map[string]repoInfo {
	var names []string
	seen := map[string]bool{}
	for _, it := range found.Items {
		if n := it.Repository.FullName; !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	out := make(map[string]repoInfo, len(names))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, name := range names {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			info := repoInfo{license: license.License{Name: "Unknown", Kind: license.Unknown}}
			var r repo
			if err := s.get(ctx, "/repos/"+name, &r); err == nil {
				info.stars = r.Stars
				if r.License == nil {
					info.license = license.NoLicense()
				} else {
					info.license = license.FromSPDX(r.License.SPDXID, r.License.Name)
				}
			}
			mu.Lock()
			out[name] = info
			mu.Unlock()
		}(name)
	}
	wg.Wait()
	return out
}

func fragment(matches []struct {
	Property string `json:"property"`
	Fragment string `json:"fragment"`
}) string {
	for _, m := range matches {
		if m.Property == "content" {
			if code := strings.Trim(m.Fragment, "\n"); strings.TrimSpace(code) != "" {
				return code
			}
		}
	}
	return ""
}

func (s *Source) get(ctx context.Context, path string, v any) error {
	base := s.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	h := http.Header{}
	h.Set("Accept", "application/vnd.github.text-match+json")
	h.Set("Authorization", "Bearer "+s.Token)
	h.Set("X-GitHub-Api-Version", "2022-11-28")
	client := s.Client
	if client == nil {
		client = &httpcache.Client{}
	}
	u := base + path
	resp, err := client.Get(ctx, u, h, u) // the token is in a header, so the URL is a safe cache key
	if err != nil {
		return err
	}
	if resp.Status != http.StatusOK {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(resp.Body, &e)
		return fmt.Errorf("github api: HTTP %d: %s", resp.Status, e.Message)
	}
	if err := json.Unmarshal(resp.Body, v); err != nil {
		return fmt.Errorf("github api: unreadable response: %w", err)
	}
	return nil
}

func (s *Source) results() int {
	if s.Results > 0 {
		return s.Results
	}
	return 10
}
