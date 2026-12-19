// @file compress.go
// @description Gzip for API answers and the DAV REPORT and PROPFIND bodies, with PocketBase's own middleware (apis.Gzip, no new dependency). Left out: the realtime event stream (compression buffers it), binary answers (photos, attachments, proxied images) and everything small.
// Used by: server.go (bound on the router after the security headers).
//
// Static files are not compressed here; the build writes .br and .gz copies and static.go serves them. DAV GET, PUT and
// the rest are single objects of a few hundred bytes. The ETag of a compressed answer is the one of the identity
// answer: a 304 does not depend on the coding, and `Vary: Accept-Encoding` is set by the middleware.
package server

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// compressMinBytes is the size below which an answer goes out as it is: gzip's framing costs more than it saves.
const compressMinBytes = 1024

// compressed says whether an answer to this request is worth compressing.
func compressed(method, urlPath string) bool {
	switch {
	case urlPath == "/api/realtime":
		return false // server-sent events must reach the client as they are written
	case strings.HasPrefix(urlPath, "/api/mail/img/"),
		strings.HasPrefix(urlPath, "/api/files/"),
		strings.HasPrefix(urlPath, "/api/backups"),
		strings.HasPrefix(urlPath, "/api/mail/messages/") && strings.Contains(urlPath, "/attachments/"),
		strings.HasPrefix(urlPath, "/api/contacts/cards/") && strings.HasSuffix(urlPath, "/photo"):
		return false // images and files are compressed already
	case strings.HasPrefix(urlPath, "/api/"):
		return true
	case strings.HasPrefix(urlPath, "/dav/"), urlPath == "/.well-known/caldav", urlPath == "/.well-known/carddav", urlPath == "/":
		return method == "PROPFIND" || method == "REPORT"
	}
	return false
}

// compressMiddleware wraps apis.Gzip for the requests compressed() accepts.
func compressMiddleware() *hook.Handler[*core.RequestEvent] {
	gz := apis.GzipWithConfig(apis.GzipConfig{MinLength: compressMinBytes})
	return &hook.Handler[*core.RequestEvent]{
		Id: "harbourCompress",
		Func: func(e *core.RequestEvent) error {
			if !compressed(e.Request.Method, e.Request.URL.Path) {
				return e.Next()
			}
			return gz.Func(e)
		},
	}
}
