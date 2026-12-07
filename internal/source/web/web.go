// Package web finds code on the open web: documentation, tutorials and
// blogs. A Finder (a search engine, or optionally an AI model with web
// search) only picks the pages; this package downloads each page itself and
// copies the code out of it, so every snippet is exactly what the page
// shows, with the page as its source.
package web

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"

	"zaxis/internal/codelang"
	"zaxis/internal/htmlcode"
	"zaxis/internal/httpcache"
	"zaxis/internal/license"
	"zaxis/internal/query"
	"zaxis/internal/snippet"
	"zaxis/internal/source"
)

// Page is a page a Finder thinks holds code for the question.
type Page struct {
	URL   string
	Title string
}

// Finder picks pages likely to contain code that answers a question.
type Finder interface {
	Find(ctx context.Context, q source.Query) ([]Page, error)
}

type Source struct {
	Finder        Finder
	Client        *httpcache.Client
	Pages         int  // pages to read (default 6)
	BlocksPerPage int  // code blocks to keep from each page (default 2)
	MaxLines      int  // skip code blocks longer than this (default 80)
	AllowPrivate  bool // allow localhost and private addresses (tests only)
}

func (s *Source) Name() string { return "web" }

// Sites with their own sources, where reading the page would lose the
// per-answer author and license those sources keep.
var skipHosts = []string{"stackoverflow.com", "stackexchange.com", "github.com", "youtube.com"}

func (s *Source) Search(ctx context.Context, q source.Query) ([]snippet.Snippet, error) {
	if s.Finder == nil {
		return nil, errors.New("no finder configured")
	}
	found, err := s.Finder.Find(ctx, q)
	if err != nil {
		return nil, err
	}

	var pages []Page
	seen := map[string]bool{}
	for _, p := range found {
		u, ok := s.usable(p.URL)
		if !ok || seen[u] {
			continue
		}
		seen[u] = true
		pages = append(pages, Page{URL: u, Title: p.Title})
		if len(pages) == orDefault(s.Pages, 6) {
			break
		}
	}

	results := make([][]snippet.Snippet, len(pages))
	var wg sync.WaitGroup
	for i, p := range pages {
		wg.Add(1)
		go func(i int, p Page) {
			defer wg.Done()
			results[i] = s.read(ctx, q, p, i)
		}(i, p)
	}
	wg.Wait()

	var out []snippet.Snippet
	for _, r := range results {
		out = append(out, r...)
	}
	if len(out) == 0 && len(pages) > 0 {
		return nil, fmt.Errorf("found %d pages but none had code blocks", len(pages))
	}
	return out, nil
}

// read downloads one page and keeps the code blocks that best match the
// question. A page that can't be read is skipped.
func (s *Source) read(ctx context.Context, q source.Query, p Page, rank int) []snippet.Snippet {
	h := http.Header{}
	h.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := client(s.Client).Get(ctx, p.URL, h, p.URL)
	if err != nil || resp.Status != http.StatusOK {
		return nil
	}
	page := string(resp.Body)
	title := htmlcode.Title(page)
	if title == "" {
		title = p.Title
	}
	blocks := htmlcode.LabeledBlocks(page, orDefault(s.MaxLines, 80))

	type block struct {
		code          string
		before, after string
		part          int
		match         float64
	}
	var ranked []block
	for i, b := range blocks {
		code := codelang.Unwrap(b.Code, q.Lang.ID)
		// Tutorials often show the same code in C++, Java, Python...: keep
		// the language asked about, and skip output and shell commands.
		if !codelang.Fits(code, q.Lang.ID, codelang.Label(b.Label)) {
			continue
		}
		ranked = append(ranked, block{code, b.Before, b.After, i + 1, query.Match(q.Keywords, code)})
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].match > ranked[j].match })
	if n := orDefault(s.BlocksPerPage, 2); len(ranked) > n {
		ranked = ranked[:n]
	}

	lic := licenseFor(p.URL)
	out := make([]snippet.Snippet, len(ranked))
	for i, b := range ranked {
		out[i] = snippet.Snippet{
			ID:         fmt.Sprintf("web:%s#%d", p.URL, b.part),
			Source:     s.Name(),
			Title:      title,
			Code:       b.code,
			TextBefore: b.before,
			TextAfter:  b.after,
			Language:   q.Lang.ID,
			URL:        p.URL,
			License:    lic,
			Part:       b.part,
			Parts:      len(blocks),
			Rank:       rank,
		}
	}
	return out
}

// usable cleans a URL and says whether to fetch it: http(s) only, no
// credentials, no sites with their own source, and (outside tests) no
// localhost or private addresses, since the URL comes from a model that
// read arbitrary web pages.
func (s *Source) usable(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", false
	}
	u.Fragment = ""
	host := strings.ToLower(u.Hostname())
	for _, skip := range skipHosts {
		if host == skip || strings.HasSuffix(host, "."+skip) {
			return "", false
		}
	}
	if !s.AllowPrivate && private(host) {
		return "", false
	}
	return u.String(), true
}

func private(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") || !strings.Contains(host, ".") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified())
}

// Licenses of code on documentation sites that publish one. Anything else
// is unknown: the page itself says what you may do with it.
var siteLicenses = []struct {
	host    string
	license license.License
}{
	// "Code samples added on or after August 20, 2010 are in the public domain."
	{"developer.mozilla.org", license.FromSPDX("CC0-1.0", "")},
	// Code in the Python documentation is under the Zero-Clause BSD license.
	{"docs.python.org", license.FromSPDX("0BSD", "")},
	{"doc.rust-lang.org", license.License{SPDX: "MIT OR Apache-2.0", Name: "MIT OR Apache-2.0", Kind: license.Permissive}},
	{"go.dev", license.FromSPDX("BSD-3-Clause", "")},
	{"pkg.go.dev", license.FromSPDX("BSD-3-Clause", "")},
}

func licenseFor(raw string) license.License {
	u, err := url.Parse(raw)
	if err == nil {
		host := strings.ToLower(u.Hostname())
		for _, s := range siteLicenses {
			if host == s.host {
				return s.license
			}
		}
	}
	return license.License{Name: "Unknown: check the page", Kind: license.Unknown}
}

func orDefault(n, def int) int {
	if n > 0 {
		return n
	}
	return def
}
