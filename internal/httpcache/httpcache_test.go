package httpcache

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestCachesOnlySuccess(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path == "/fail" {
			http.Error(w, `{"error":"nope"}`, http.StatusBadRequest)
			return
		}
		w.Write([]byte("hello"))
	}))
	defer srv.Close()

	c := &Client{Dir: t.TempDir(), TTL: time.Hour}
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		resp, err := c.Get(ctx, srv.URL+"/ok", nil, "ok")
		if err != nil || string(resp.Body) != "hello" {
			t.Fatalf("get %d: %v %q", i, err, resp.Body)
		}
		if resp.Cached != (i == 1) {
			t.Errorf("get %d: cached = %v", i, resp.Cached)
		}
	}
	if hits != 1 {
		t.Errorf("server hit %d times, want 1", hits)
	}

	for i := 0; i < 2; i++ {
		resp, err := c.Get(ctx, srv.URL+"/fail", nil, "fail")
		if err != nil || resp.Status != http.StatusBadRequest || resp.Cached {
			t.Fatalf("fail %d: %v %+v", i, err, resp)
		}
	}
	if hits != 3 {
		t.Errorf("errors must not be cached: server hit %d times, want 3", hits)
	}
}

func TestPostFormAndForget(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			t.Errorf("%s with %q", r.Method, r.Header.Get("Content-Type"))
		}
		w.Write(body)
	}))
	defer srv.Close()

	c := &Client{Dir: t.TempDir(), TTL: time.Hour}
	ctx := context.Background()
	form := url.Values{"q": {"reverse a list"}}
	for i := 0; i < 2; i++ {
		resp, err := c.PostForm(ctx, srv.URL, form, nil, "k")
		if err != nil || string(resp.Body) != "q=reverse+a+list" {
			t.Fatalf("post %d: %v %q", i, err, resp.Body)
		}
	}
	c.Forget("k")
	c.PostForm(ctx, srv.URL, form, nil, "k")
	if hits != 2 {
		t.Errorf("server hit %d times, want 2 (cached once, then forgotten)", hits)
	}
}
