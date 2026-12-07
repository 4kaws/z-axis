package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"zaxis/internal/httpcache"
	"zaxis/internal/query"
	"zaxis/internal/source"
)

// These finders use ordinary search engines, so web search works without
// any AI model or account.

// SearchPhrase is what goes into a search engine: the question, with the
// language in front unless the question already names it, and without the
// sites that have their own sources. When the code around the cursor
// leans on a library ("pd." twice nearby), its name goes in too.
func SearchPhrase(q source.Query) string {
	phrase := strings.TrimSpace(q.Text)
	if lib := q.Context.FocusLibrary(); lib != nil && q.Context.Strong() {
		words := append([]string{lib.Name, lib.Tag}, lib.Aliases...)
		if !mentions(phrase, words) {
			phrase = lib.Name + " " + phrase
		}
	}
	name := q.Lang.Tag
	if name == "" {
		name = q.Lang.ID // a language zaxis doesn't know, named as the editor names it
	}
	if name != "" && !mentions(phrase, q.Lang.Words()) {
		phrase = name + " " + phrase
	}
	return phrase + " -site:stackoverflow.com -site:github.com"
}

func mentions(text string, langWords []string) bool {
	for _, w := range query.Words(text) {
		for _, l := range langWords {
			if w == l {
				return true
			}
		}
	}
	return false
}

// DuckDuckGo searches with DuckDuckGo's HTML page, the one it serves to
// browsers without JavaScript. It needs no key. When DuckDuckGo decides a
// computer is searching too often it asks for a CAPTCHA, which zaxis
// reports instead of trying to get around.
type DuckDuckGo struct {
	Client  *httpcache.Client
	BaseURL string // default https://html.duckduckgo.com
}

// ErrSearchLimited means a search engine stopped answering for a while.
var ErrSearchLimited = errors.New("DuckDuckGo is asking this computer to prove it's a person, so it won't answer zaxis for a few minutes. " +
	"Try again later, or use another search engine (see zaxis help)")

var (
	anchor  = regexp.MustCompile(`(?is)<a\b([^>]*)>(.*?)</a>`)
	hrefAt  = regexp.MustCompile(`(?i)\bhref="([^"]*)"`)
	resultA = regexp.MustCompile(`(?i)\bclass="result__a"`)
	tags    = regexp.MustCompile(`<[^>]+>`)
)

func (d *DuckDuckGo) Find(ctx context.Context, q source.Query) ([]Page, error) {
	base := d.BaseURL
	if base == "" {
		base = "https://html.duckduckgo.com"
	}
	form := url.Values{"q": {SearchPhrase(q)}}
	key := "duckduckgo:" + form.Encode()
	// The search form on that page submits with POST, so zaxis does too.
	resp, err := client(d.Client).PostForm(ctx, base+"/html/", form, http.Header{"Accept": {"text/html"}}, key)
	if err != nil {
		return nil, err
	}
	page := string(resp.Body)
	if resp.Status == http.StatusAccepted || strings.Contains(page, "anomaly-modal") {
		client(d.Client).Forget(key)
		return nil, ErrSearchLimited
	}
	if resp.Status != http.StatusOK {
		return nil, fmt.Errorf("DuckDuckGo answered with HTTP %d", resp.Status)
	}
	return duckDuckGoResults(page), nil
}

func duckDuckGoResults(page string) []Page {
	var pages []Page
	for _, m := range anchor.FindAllStringSubmatch(page, -1) {
		attrs, text := m[1], m[2]
		if !resultA.MatchString(attrs) {
			continue
		}
		h := hrefAt.FindStringSubmatch(attrs)
		if h == nil {
			continue
		}
		target := resultURL(html.UnescapeString(h[1]))
		if target == "" {
			continue // an ad, or a link back into DuckDuckGo
		}
		pages = append(pages, Page{URL: target, Title: plain(text)})
	}
	return pages
}

// resultURL unwraps DuckDuckGo's redirect links (//duckduckgo.com/l/?uddg=...).
func resultURL(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if strings.HasSuffix(u.Hostname(), "duckduckgo.com") {
		if u.Path != "/l/" {
			return ""
		}
		return u.Query().Get("uddg")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return href
}

// SearXNG searches with a SearXNG instance: an open-source search engine you
// can run yourself. Its JSON output must be turned on (search.formats in
// its settings.yml).
type SearXNG struct {
	Client  *httpcache.Client
	BaseURL string // the instance, e.g. http://localhost:8888
}

func (s *SearXNG) Find(ctx context.Context, q source.Query) ([]Page, error) {
	u := strings.TrimRight(s.BaseURL, "/") + "/search?" + url.Values{"q": {SearchPhrase(q)}, "format": {"json"}}.Encode()
	resp, err := client(s.Client).Get(ctx, u, http.Header{"Accept": {"application/json"}}, "searxng:"+u)
	if err != nil {
		return nil, err
	}
	switch {
	case resp.Status == http.StatusForbidden:
		return nil, errors.New("this SearXNG instance doesn't allow JSON results: add json to search.formats in its settings.yml")
	case resp.Status != http.StatusOK:
		return nil, fmt.Errorf("SearXNG answered with HTTP %d", resp.Status)
	}
	var body struct {
		Results []struct{ URL, Title string } `json:"results"`
	}
	if err := json.Unmarshal(resp.Body, &body); err != nil {
		return nil, fmt.Errorf("SearXNG: %w", err)
	}
	pages := make([]Page, 0, len(body.Results))
	for _, r := range body.Results {
		pages = append(pages, Page{URL: r.URL, Title: plain(r.Title)})
	}
	return pages, nil
}

// Brave searches with the Brave Search API, which needs a key from
// https://brave.com/search/api/.
type Brave struct {
	Client  *httpcache.Client
	Key     string
	BaseURL string // default https://api.search.brave.com
}

func (b *Brave) Find(ctx context.Context, q source.Query) ([]Page, error) {
	base := b.BaseURL
	if base == "" {
		base = "https://api.search.brave.com"
	}
	u := base + "/res/v1/web/search?" + url.Values{"q": {SearchPhrase(q)}, "count": {"20"}}.Encode()
	h := http.Header{"Accept": {"application/json"}, "X-Subscription-Token": {b.Key}}
	// The cache key leaves out the API key.
	resp, err := client(b.Client).Get(ctx, u, h, "brave:"+u)
	if err != nil {
		return nil, err
	}
	switch resp.Status {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errors.New("Brave Search didn't accept the API key")
	case http.StatusTooManyRequests:
		return nil, errors.New("Brave Search: this key has used up its searches for now")
	default:
		return nil, fmt.Errorf("Brave Search answered with HTTP %d", resp.Status)
	}
	var body struct {
		Web struct {
			Results []struct{ URL, Title string } `json:"results"`
		} `json:"web"`
	}
	if err := json.Unmarshal(resp.Body, &body); err != nil {
		return nil, fmt.Errorf("Brave Search: %w", err)
	}
	pages := make([]Page, 0, len(body.Web.Results))
	for _, r := range body.Web.Results {
		pages = append(pages, Page{URL: r.URL, Title: plain(r.Title)})
	}
	return pages, nil
}

func plain(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(s, ""))), " ")
}

func client(c *httpcache.Client) *httpcache.Client {
	if c == nil {
		return &httpcache.Client{}
	}
	return c
}
