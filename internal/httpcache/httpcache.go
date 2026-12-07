// Package httpcache is a small HTTP client with an on-disk cache, so
// asking the same question twice doesn't spend API quota again (Stack
// Exchange allows 300 requests a day without a key).
package httpcache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxBody = 16 << 20

type Client struct {
	HTTP      *http.Client  // nil means http.DefaultClient
	Dir       string        // cache directory; empty turns the cache off
	TTL       time.Duration // how long a cached response stays fresh
	UserAgent string
}

type Response struct {
	Status int
	Body   []byte
	Cached bool
}

// Get fetches url. cacheKey names the response in the cache and must not
// contain secrets (API keys, tokens); pass "" to bypass the cache. Only 200
// responses are cached. Non-200 bodies are returned so callers can read the
// API's error message.
func (c *Client) Get(ctx context.Context, url string, header http.Header, cacheKey string) (*Response, error) {
	return c.do(ctx, http.MethodGet, url, nil, header, cacheKey)
}

// PostForm submits a form the way a browser does, with the same caching
// rules as Get.
func (c *Client) PostForm(ctx context.Context, url string, form url.Values, header http.Header, cacheKey string) (*Response, error) {
	h := header.Clone()
	if h == nil {
		h = http.Header{}
	}
	h.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.do(ctx, http.MethodPost, url, strings.NewReader(form.Encode()), h, cacheKey)
}

// Forget drops a cached response, for a 200 that turned out to be unusable.
func (c *Client) Forget(cacheKey string) {
	if path := c.path(cacheKey); path != "" {
		os.Remove(path)
	}
}

func (c *Client) do(ctx context.Context, method, url string, body io.Reader, header http.Header, cacheKey string) (*Response, error) {
	path := c.path(cacheKey)
	if path != "" {
		if fi, err := os.Stat(path); err == nil && time.Since(fi.ModTime()) < c.TTL {
			if body, err := os.ReadFile(path); err == nil {
				return &Response{Status: http.StatusOK, Body: body, Cached: true}, nil
			}
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}
	for k, vs := range header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, err
	}
	if path != "" && resp.StatusCode == http.StatusOK {
		store(path, data)
	}
	return &Response{Status: resp.StatusCode, Body: data}, nil
}

func (c *Client) path(key string) string {
	if c.Dir == "" || key == "" || c.TTL <= 0 {
		return ""
	}
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(c.Dir, hex.EncodeToString(sum[:]))
}

// store writes the body atomically. Failing to cache is not an error.
func store(path string, body []byte) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, "tmp-*")
	if err != nil {
		return
	}
	_, werr := tmp.Write(body)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), path) != nil {
		os.Remove(tmp.Name())
	}
}
