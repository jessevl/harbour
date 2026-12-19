// @file routes.go
// @description The HTTP handlers of docs/api/family.md: the family home page, dish suggestions and the family settings. Each starts with household.Require. Today's own endpoint is gone; its engine (today.go) answers GET /api/home.
// Used by: internal/server (registerRoutes).
package family

import (
	"errors"
	"net/http"
	"strconv"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/visibility"
)

// RegisterRoutes binds the family endpoints and declares the exits for the visibility matrix.
func RegisterRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.GET("/api/family/dishes", s.dishes)
	r.GET("/api/home", s.home)
	r.GET("/api/family/settings", s.getSettings)
	r.PATCH("/api/family/settings", s.patchSettings)

	for _, exit := range []string{
		"GET /api/family/dishes",
		"GET /api/family/settings", "PATCH /api/family/settings", "REALTIME family/settings", "GET /api/home",
	} {
		visibility.Exit(exit)
	}
}

// fail maps the service's errors: a bad field is a 400, API errors pass as they are, the rest is a 500.
func fail(e *core.RequestEvent, err error) error {
	var fe *fieldError
	var apiErr *router.ApiError
	switch {
	case errors.As(err, &fe):
		return fieldsError(e, fe.Message, map[string]string{fe.Field: fe.Message})
	case errors.As(err, &apiErr):
		return apiErr
	}
	return e.InternalServerError("", err)
}

func (s *Service) home(e *core.RequestEvent) error {
	p, err := household.Require(e, household.RoleAdult, household.RoleKid)
	if err != nil {
		return err
	}
	ctx, date := e.Request.Context(), e.Request.URL.Query().Get("date")
	ver, cheap := s.HomeVersion(ctx, p, date)
	if cheap && etagMatches(e.Request.Header.Get("If-None-Match"), ver) {
		e.Response.Header().Set("ETag", `"`+ver+`"`)
		e.Response.Header().Set("Cache-Control", "private, no-cache")
		return e.NoContent(http.StatusNotModified)
	}
	out, err := s.buildHome(ctx, p, date, ver)
	if err != nil {
		return fail(e, err)
	}
	return respond(e, out.Version, out)
}

func (s *Service) dishes(e *core.RequestEvent) error {
	if _, err := household.Require(e, household.RoleAdult, household.RoleKid); err != nil {
		return err
	}
	q := e.Request.URL.Query()
	limit := DefaultDishLimit
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return fieldsError(e, "limit must be a number", map[string]string{"limit": "must be a number"})
		}
		limit = n
	}
	out, err := s.Dishes(e.Request.Context(), q.Get("q"), limit)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) getSettings(e *core.RequestEvent) error {
	p, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	out, err := s.Settings(e.Request.Context(), p)
	if err != nil {
		return fail(e, err)
	}
	return respond(e, out.Version, out)
}

func (s *Service) patchSettings(e *core.RequestEvent) error {
	p, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	var in SettingsChange
	if err := e.BindBody(&in); err != nil {
		return fieldsError(e, "The request body is not readable.", map[string]string{"body": err.Error()})
	}
	out, err := s.Change(e.Request.Context(), p, in)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, out)
}
