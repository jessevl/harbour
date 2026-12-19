// @file routes.go
// @description Route registration for care: every endpoint of docs/api/care.md except the Care calendar and push subscriptions, the exits for the visibility matrix, and the daily job that withdraws asks for days that passed.
// Used by: internal/server (registerRoutes).
package care

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/jobs"
	"harbour/internal/visibility"
)

// RegisterRoutes binds the care endpoints. Every handler starts with household.Require (the answers endpoints, where the
// token is the credential, excepted).
func RegisterRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.GET("/api/care/settings", s.getSettings)
	r.PUT("/api/care/settings", s.putSettings)

	r.GET("/api/care/places", s.listPlaces)
	r.POST("/api/care/places", s.createPlace)
	r.PATCH("/api/care/places/{id}", s.patchPlace)
	r.DELETE("/api/care/places/{id}", s.deletePlace)
	r.GET("/api/care/places/{id}/closed", s.placeClosed)
	r.POST("/api/care/closures", s.createClosure)
	r.DELETE("/api/care/closures/{id}", s.deleteClosure)

	r.GET("/api/care/plan", s.getPlan)
	r.POST("/api/care/rules", s.createRules)
	r.PATCH("/api/care/rules/{id}", s.patchRule)
	r.DELETE("/api/care/rules/{id}", s.deleteRule)
	r.PATCH("/api/care/series/{series}", s.patchSeries)
	r.PUT("/api/care/series/{series}", s.replaceSeries)
	r.DELETE("/api/care/series/{series}", s.deleteSeries)
	r.POST("/api/care/preview", s.previewRules)

	r.GET("/api/care/week", s.getWeek)
	r.GET("/api/care/day", s.getDay)

	r.POST("/api/care/overrides", s.createOverride)
	r.DELETE("/api/care/overrides/{id}", s.deleteOverride)
	r.POST("/api/care/swap", s.swap)

	r.PATCH("/api/care/handoffs", s.patchHandoffs)
	r.POST("/api/care/handoffs", s.createHandoff)
	r.DELETE("/api/care/handoffs/{id}", s.deleteHandoff)
	r.POST("/api/care/handoffs/done", s.checkIn)
	r.DELETE("/api/care/handoffs/done", s.undoCheckIn)

	r.GET("/api/care/sick", s.getSick)
	r.POST("/api/care/sick", s.postSick)

	r.GET("/api/care/contacts", s.listContacts)
	r.POST("/api/care/away", s.createAway)
	r.DELETE("/api/care/away/{id}", s.deleteAway)

	r.GET("/api/care/asks", s.listAsks)
	r.POST("/api/care/asks", s.createHandoffAsk)
	r.DELETE("/api/care/asks/{id}", s.withdrawAsk)
	r.GET("/api/care/answers/{token}", s.getAnswer)
	r.POST("/api/care/answers/{token}", s.postAnswer)

	for _, exit := range []string{
		"GET /api/care/week", "GET /api/care/day", "GET /api/care/plan",
		"GET /api/care/sick", "GET /api/care/asks", "GET /api/care/contacts", "REALTIME care", "REALTIME care/asks",
	} {
		visibility.Exit(exit)
	}
}

// JobPlanEvents is the queued job that writes the plan's handoff events (migration 036a queues it once for a
// household that had care before they were events).
const JobPlanEvents = "care-plan-events"

// RegisterJobs schedules the daily expiry of asks for days that passed (care-ask-expire) and the nightly run of the
// plan's handoff events (care-plan-events: the days the care does not happen are written ahead as today moves), and
// handles the queued JobPlanEvents.
func RegisterJobs(app core.App, s *Service) {
	jobs.Every(app, "care-ask-expire", "17 3 * * *", s.ExpireAsks)
	jobs.Every(app, "care-plan-events", "23 3 * * *", func() error { return s.SyncPlanEvents(context.Background()) })
	if m := jobs.Get(app); m != nil {
		m.Register(JobPlanEvents, func(ctx context.Context, _ jobs.Job) error { return s.SyncPlanEvents(ctx) }, jobs.Options{Timeout: 15 * time.Minute})
	}
}
