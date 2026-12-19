// @file routes.go
// @description Binds the published-calendar endpoints of docs/api/calendars.md and declares the public feed as an exit for the visibility matrix.
// Used by: internal/server (registerRoutes).
package share

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/visibility"
)

// RegisterRoutes binds the endpoints.
func RegisterRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	// A calendar published as a link: managed by its owner, served to anyone with the secret address.
	r.GET("/api/calendar/collections/{id}/feed", s.feedGet)
	r.PUT("/api/calendar/collections/{id}/feed", s.feedPut)
	r.DELETE("/api/calendar/collections/{id}/feed", s.feedRevoke)
	r.GET("/api/feed/{token}/calendar.ics", s.feedServe)

	visibility.Exit("GET /api/feed/{token}/calendar.ics")
}
