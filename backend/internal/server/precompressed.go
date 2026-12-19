// @file precompressed.go
// @description Serves the build's pre-compressed copies (frontend/scripts/precompress.mjs writes `x.js.br` and `x.js.gz` next to `x.js`): brotli when the browser accepts it, else gzip, else the file itself. Nothing is compressed at request time.
// Used by: static.go.
//
// The headers of the plain file stay: the cache policy is set by the caller before this runs (immutable assets,
// no-cache for sw.js and the manifest), the type is the original's, and `Vary: Accept-Encoding` tells caches that the
// body depends on the request.
package server

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// encodings in the order of preference, with the extension of each copy.
var encodings = []struct{ name, ext string }{{"br", ".br"}, {"gzip", ".gz"}}

// acceptsEncoding says whether an Accept-Encoding header lists the coding with a quality above zero.
func acceptsEncoding(header, coding string) bool {
	for _, part := range strings.Split(header, ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(name), coding) {
			continue
		}
		q := 1.0
		if _, v, ok := strings.Cut(strings.ReplaceAll(strings.ToLower(params), " ", ""), "q="); ok {
			q, _ = strconv.ParseFloat(v, 64)
		}
		return q > 0
	}
	return false
}

// servePrecompressed answers with the copy of urlPath the request accepts. served is false when there is none (the
// caller serves the plain file). A request for a copy itself ("x.js.gz") is not treated here.
func servePrecompressed(e *core.RequestEvent, fsys fs.FS, urlPath string) (served bool, err error) {
	if e.Request.Method != http.MethodGet && e.Request.Method != http.MethodHead {
		return false, nil
	}
	name := strings.TrimPrefix(path.Clean(urlPath), "/")
	e.Response.Header().Add("Vary", "Accept-Encoding")
	accept := e.Request.Header.Get("Accept-Encoding")
	// A copy older than the file it was made from is stale (the file was changed after the build): the file wins.
	var original time.Time
	if o, err := fs.Stat(fsys, name); err == nil {
		original = o.ModTime()
	}
	for _, enc := range encodings {
		if !acceptsEncoding(accept, enc.name) {
			continue
		}
		f, err := fsys.Open(name + enc.ext)
		if err != nil {
			continue
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || info.IsDir() || info.ModTime().Before(original) {
			continue
		}
		rs, ok := f.(io.ReadSeeker)
		if !ok {
			continue
		}
		h := e.Response.Header()
		ctype := mime.TypeByExtension(path.Ext(name))
		if ctype == "" {
			ctype = "application/octet-stream"
		}
		h.Set("Content-Type", ctype)
		h.Set("Content-Encoding", enc.name)
		// A range of a compressed body is meaningless to the browser; ask for the whole file.
		e.Request.Header.Del("Range")
		http.ServeContent(e.Response, e.Request, name, time.Time{}, rs)
		return true, nil
	}
	return false, nil
}
