// @file static.go
// @description Serves the built SPA with an index.html fallback and the cache policy: immutable hashed assets, revalidated everything else. The cache policy, the build lookup and the .webmanifest type are Frameer's Go kit (static).
//
// The frontend is looked for in the image (/app/frontend/dist) and in the repository.
// Used by: internal/server.
package server

import (
	"io/fs"
	"path"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	kitstatic "github.com/jessevl/frameer/go/static"
)

// cacheControl is Harbour's policy for a request path: the kit's, with the service worker and the manifest no-cache,
// so a new version of the app is noticed on the next visit.
func cacheControl(urlPath string) string {
	return kitstatic.CacheControl(urlPath, "/sw.js", "/manifest.webmanifest")
}

// staticHandler serves files from fsys. Paths without an extension are app routes and get index.html.
func staticHandler(fsys fs.FS) func(*core.RequestEvent) error {
	files := apis.Static(fsys, false)
	return func(e *core.RequestEvent) error {
		urlPath := e.Request.URL.Path
		if urlPath == "/api" || strings.HasPrefix(urlPath, "/api/") {
			return e.NotFoundError("The requested resource wasn't found.", nil)
		}

		e.Response.Header().Set("Cache-Control", cacheControl(urlPath))
		if strings.HasPrefix(path.Clean(urlPath), "/fonts/") {
			// A mail is read in a sandboxed frame whose origin is opaque, and a font fetched from a frame needs this header. The fonts are the app's own public files.
			e.Response.Header().Set("Access-Control-Allow-Origin", "*")
		}
		if path.Ext(urlPath) != "" {
			if served, err := servePrecompressed(e, fsys, urlPath); served {
				return err
			}
			return files(e)
		}
		// Invitation and setup claim links (/invite/<token>, /claim/<token>) carry a token: it must not travel on in a
		// Referer or into a search index.
		if strings.HasPrefix(urlPath, "/invite/") || strings.HasPrefix(urlPath, "/claim/") {
			h := e.Response.Header()
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("X-Robots-Tag", "noindex, nofollow")
		}
		if served, err := servePrecompressed(e, fsys, "/index.html"); served {
			return err
		}
		return e.FileFS(fsys, "index.html")
	}
}
