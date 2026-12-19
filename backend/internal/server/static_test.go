// @file static_test.go
// @description Tests the cache policy of the static files and the headers of the invitation and claim links.
package server

import (
	"io/fs"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	kitstatic "github.com/jessevl/frameer/go/static"
)

func TestCacheControlPolicy(t *testing.T) {
	cases := map[string]string{
		"/assets/index-abc123.js": kitstatic.CacheImmutable,
		"/sw.js":                  kitstatic.CacheNoCache,
		"/manifest.webmanifest":   kitstatic.CacheNoCache,
		"/index.html":             kitstatic.CacheRevalidate,
		"/icons/icon-192.png":     kitstatic.CacheRevalidate,
	}
	for path, want := range cases {
		if got := cacheControl(path); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
}

// serve runs the static handler for one path over a tiny build.
func serve(t *testing.T, fsys fs.FS, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", path, nil)
	// The router sets the wildcard that apis.Static serves a file by.
	req.SetPathValue(apis.StaticWildcardParam, strings.TrimPrefix(path, "/"))
	e := &core.RequestEvent{Event: router.Event{Response: rec, Request: req}}
	if err := staticHandler(fsys)(e); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return rec
}

// Invitation and claim links carry a token: it must not travel in a Referer or into an index.
func TestTokenPathsServeTheAppWithPrivateHeaders(t *testing.T) {
	fsys := fstest.MapFS{"index.html": {Data: []byte("APP")}}
	for _, path := range []string{"/invite/abc_DEF-123", "/claim/abc_DEF-123"} {
		rec := serve(t, fsys, path)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "APP") {
			t.Fatalf("%s: got %d %q, want the app", path, rec.Code, rec.Body.String())
		}
		h := rec.Header()
		if h.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(h.Get("X-Robots-Tag"), "noindex") {
			t.Errorf("%s headers: %v", path, h)
		}
	}
	if app := serve(t, fsys, "/care/today"); app.Header().Get("Referrer-Policy") != "" {
		t.Errorf("an app route got a Referrer-Policy: %v", app.Header())
	}
}

// The worker and the manifest are always asked for again, and each has the type a browser needs to accept it.
func TestWorkerAndManifestHeaders(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":           {Data: []byte("APP")},
		"sw.js":                {Data: []byte("self.skipWaiting()")},
		"manifest.webmanifest": {Data: []byte(`{"name":"Harbour"}`)},
	}
	sw := serve(t, fsys, "/sw.js")
	if sw.Header().Get("Cache-Control") != "no-cache" || !strings.Contains(sw.Header().Get("Content-Type"), "javascript") {
		t.Errorf("sw.js: %v", sw.Header())
	}
	manifest := serve(t, fsys, "/manifest.webmanifest")
	if manifest.Header().Get("Cache-Control") != "no-cache" || !strings.HasPrefix(manifest.Header().Get("Content-Type"), "application/manifest+json") {
		t.Errorf("manifest: %v", manifest.Header())
	}
}

// The build's .br and .gz copies are served to a browser that accepts them, with the plain file's type and cache policy.
func TestPrecompressedCopiesAreServed(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":           {Data: []byte("APP")},
		"assets/app-1.js":      {Data: []byte("PLAIN")},
		"assets/app-1.js.gz":   {Data: []byte("GZIP")},
		"assets/app-1.js.br":   {Data: []byte("BROTLI")},
		"sw.js":                {Data: []byte("SW")},
		"sw.js.gz":             {Data: []byte("SWGZ")},
		"assets/other-2.css":   {Data: []byte("CSS")},
		"assets/gzonly-3.json": {Data: []byte("J")},
		// The file was changed after the copy was made: the copy is stale and is not sent.
		"assets/stale-4.js":    {Data: []byte("NEW"), ModTime: time.Unix(2000, 0)},
		"assets/stale-4.js.gz": {Data: []byte("OLDGZ"), ModTime: time.Unix(1000, 0)},
	}
	get := func(path, accept string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		req.SetPathValue(apis.StaticWildcardParam, strings.TrimPrefix(path, "/"))
		if accept != "" {
			req.Header.Set("Accept-Encoding", accept)
		}
		e := &core.RequestEvent{Event: router.Event{Response: rec, Request: req}}
		if err := staticHandler(fsys)(e); err != nil {
			t.Fatal(err)
		}
		return rec
	}
	cases := []struct{ path, accept, body, enc, cache string }{
		{"/assets/app-1.js", "gzip, br", "BROTLI", "br", kitstatic.CacheImmutable},
		{"/assets/app-1.js", "gzip", "GZIP", "gzip", kitstatic.CacheImmutable},
		{"/assets/app-1.js", "br;q=0, gzip", "GZIP", "gzip", kitstatic.CacheImmutable},
		{"/assets/app-1.js", "", "PLAIN", "", kitstatic.CacheImmutable},
		{"/assets/other-2.css", "br, gzip", "CSS", "", kitstatic.CacheImmutable},
		{"/assets/stale-4.js", "gzip", "NEW", "", kitstatic.CacheImmutable},
		{"/sw.js", "gzip", "SWGZ", "gzip", kitstatic.CacheNoCache},
	}
	for _, c := range cases {
		rec := get(c.path, c.accept)
		if rec.Body.String() != c.body || rec.Header().Get("Content-Encoding") != c.enc || rec.Header().Get("Cache-Control") != c.cache {
			t.Errorf("%s with %q: %q %q %q, want %q %q %q", c.path, c.accept, rec.Body.String(), rec.Header().Get("Content-Encoding"), rec.Header().Get("Cache-Control"), c.body, c.enc, c.cache)
		}
		if c.enc != "" && !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
			t.Errorf("%s: no Vary", c.path)
		}
	}
	if ct := get("/assets/app-1.js", "br").Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Errorf("type %q", ct)
	}
}

// A mail's sandboxed frame has an opaque origin: its font fetch from /fonts/ needs the header, and nothing else gets it.
func TestFontsAreReadableFromTheMailFrame(t *testing.T) {
	fsys := fstest.MapFS{"index.html": {Data: []byte("APP")}, "fonts/f.woff2": {Data: []byte("F")}, "assets/a.js": {Data: []byte("J")}}
	if got := serve(t, fsys, "/fonts/f.woff2").Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("font: Access-Control-Allow-Origin = %q", got)
	}
	if got := serve(t, fsys, "/assets/a.js").Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("script: Access-Control-Allow-Origin = %q", got)
	}
}
