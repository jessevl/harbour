// @file adapters.go
// @description Wiring: the adapter that makes *visibility.Service a Visibility, and RegisterRoutes, which mounts the server on PocketBase's router.
// Used by: internal/server (routes.go).
//
// The routes are registered per method: Go's mux reports a conflict between "/dav/{path...}" for every method and the
// "GET /{path...}" fallback of the SPA, but "GET /dav/{path...}" is strictly more specific than the fallback.
package dav

import (
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/visibility"
)

type visAdapter struct{ *visibility.Service }

// NewVisibility wraps the visibility service for dav.
func NewVisibility(s *visibility.Service) Visibility { return visAdapter{s} }

func (a visAdapter) Redact(root *contentline.Component, level Level, c *calstore.Collection, v Viewer) *contentline.Component {
	return visibility.RedactCalendar(root, level, c, v, a.Service)
}

func (a visAdapter) RedactedETag(stored string, level Level) string {
	return visibility.RedactedETag(stored, level)
}

// exits are the places where DAV hands calendar or contact data to a person.
var exits = []string{
	"DAV PROPFIND", "DAV GET", "DAV REPORT calendar-query", "DAV REPORT calendar-multiget", "DAV REPORT free-busy-query",
	"DAV REPORT sync-collection", "DAV REPORT addressbook-query", "DAV REPORT addressbook-multiget",
}

// RegisterRoutes mounts /dav/, the well-known paths and PROPFIND on "/". It declares the exits of the visibility matrix,
// hands the client address PocketBase worked out to the limiter, and writes the limiter windows on shutdown.
func RegisterRoutes(r *router.Router[*core.RequestEvent], app core.App, s *Server) {
	for _, e := range exits {
		visibility.Exit(e)
	}
	h := func(e *core.RequestEvent) error {
		s.ServeHTTP(e.Response, WithClientIP(e.Request, e.RealIP()))
		return nil
	}
	// DAV clients send `Authorization: Basic ...` with a device password. PocketBase's rejectUnknownToken middleware
	// (v0.42) answers 401 to any Authorization header it cannot load a record from, so these routes, and only these,
	// leave it out: authenticate (auth.go) checks the device password itself and answers 401 for a wrong one.
	for _, m := range methods {
		r.Route(m, "/dav/{path...}", h).Unbind(apis.DefaultRejectUnknownTokenMiddlewareId)
		r.Route(m, "/.well-known/caldav", h).Unbind(apis.DefaultRejectUnknownTokenMiddlewareId)
		r.Route(m, "/.well-known/carddav", h).Unbind(apis.DefaultRejectUnknownTokenMiddlewareId)
	}
	r.Route("PROPFIND", "/{$}", h).Unbind(apis.DefaultRejectUnknownTokenMiddlewareId)
	app.OnTerminate().BindFunc(func(e *core.TerminateEvent) error {
		_ = s.Flush()
		return e.Next()
	})
}
