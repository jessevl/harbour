// @file routes.go
// @description The HTTP handlers of docs/api/calendars.md: collections, the window, objects, events, birthdays, status, search and Recently deleted. Each starts with household.Require.
// Used by: internal/server (registerRoutes).
package calendar

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/contentline"
	"harbour/internal/household"
	"harbour/internal/recur"
	"harbour/internal/visibility"
)

// RegisterRoutes binds the calendar endpoints.
func RegisterRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.GET("/api/calendar/collections", s.h(s.listCollections))
	r.POST("/api/calendar/collections", s.h(s.createCollection))
	r.PATCH("/api/calendar/collections/{id}", s.h(s.patchCollection))
	r.DELETE("/api/calendar/collections/{id}", s.h(s.deleteCollection))

	r.GET("/api/calendar/range", s.h(s.rangeHandler))
	r.GET("/api/calendar/objects/{id}", s.h(s.getObject))
	r.GET("/api/calendar/status", s.h(s.statusHandler))
	r.GET("/api/calendar/birthdays", s.h(s.birthdaysHandler))
	r.GET("/api/calendar/search", s.h(s.searchHandler))
	r.GET("/api/calendar/free", s.h(s.freeHandler))
	r.POST("/api/calendar/objects/{id}/duplicate", s.h(s.duplicateEvent))

	r.POST("/api/calendar/events", s.h(s.createEvent))
	r.PATCH("/api/calendar/events/{id}", s.h(s.patchEvent))
	r.DELETE("/api/calendar/events/{id}", s.h(s.deleteEvent))
	r.POST("/api/calendar/events/{id}/invitations", s.h(s.inviteEvent))
	r.POST("/api/calendar/events/{id}/restore", s.h(s.restoreEvent))

	r.GET("/api/calendar/deleted", s.h(s.listDeleted))
	r.POST("/api/calendar/deleted/{id}/restore", s.h(s.restoreDeleted))
	r.DELETE("/api/calendar/deleted/{id}", s.h(s.forgetDeleted))

	r.POST("/api/calendar/import/preview", s.h(s.previewImport))
	r.POST("/api/calendar/import", s.h(s.importFile))
	r.POST("/api/calendar/import/undo", s.h(s.undoImport))

	for _, exit := range []string{
		"GET /api/calendar/range", "GET /api/calendar/objects/{id}", "GET /api/calendar/search", "GET /api/calendar/free",
		"GET /api/calendar/status", "GET /api/calendar/birthdays", "GET /api/calendar/deleted",
		"PATCH /api/calendar/events/{id}",
	} {
		visibility.Exit(exit)
	}
}

// h wraps a handler: it starts with household.Require and maps the service's errors to the API's answers.
func (s *Service) h(fn func(e *core.RequestEvent, v visibility.Viewer) error) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		p, err := household.Require(e)
		if err != nil {
			return err
		}
		if err := fn(e, visibility.ViewerOf(p.Record())); err != nil {
			var re *RangeError
			if asRange(err, &re) {
				return fieldsError(e, re.Message, map[string]string{re.Field: re.Message})
			}
			return fail(e, err)
		}
		return nil
	}
}

func asRange(err error, target **RangeError) bool {
	re, ok := err.(*RangeError)
	if ok {
		*target = re
	}
	return ok
}

func bind(e *core.RequestEvent, into any) error {
	if err := e.BindBody(into); err != nil {
		return badFields("The request body is not readable.", map[string]string{"body": err.Error()})
	}
	return nil
}

func (s *Service) listCollections(e *core.RequestEvent, v visibility.Viewer) error {
	out, err := s.Collections(e.Request.Context(), v)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) createCollection(e *core.RequestEvent, v visibility.Viewer) error {
	var in CreateCollectionInput
	if err := bind(e, &in); err != nil {
		return err
	}
	out, err := s.CreateCollection(e.Request.Context(), v, in)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusCreated, out)
}

func (s *Service) patchCollection(e *core.RequestEvent, v visibility.Viewer) error {
	var in PatchCollectionInput
	if err := bind(e, &in); err != nil {
		return err
	}
	out, err := s.PatchCollection(e.Request.Context(), v, e.Request.PathValue("id"), in)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) deleteCollection(e *core.RequestEvent, v visibility.Viewer) error {
	var in struct {
		Name string `json:"name"`
	}
	if err := bind(e, &in); err != nil {
		return err
	}
	if err := s.DeleteCollection(e.Request.Context(), v, e.Request.PathValue("id"), in.Name); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

// etagMatches compares an If-None-Match header with a version; the quotes and a weak mark are optional.
func etagMatches(header, version string) bool {
	for _, part := range strings.Split(header, ",") {
		part = strings.Trim(strings.TrimPrefix(strings.TrimSpace(part), "W/"), `"`)
		if part == version {
			return true
		}
	}
	return false
}

func (s *Service) rangeHandler(e *core.RequestEvent, v visibility.Viewer) error {
	q := e.Request.URL.Query()
	in := RangeQuery{From: q.Get("from"), To: q.Get("to"), TZ: q.Get("tz")}
	if c := q.Get("collections"); c != "" {
		in.Collections = strings.Split(c, ",")
	}
	ctx := e.Request.Context()
	version, err := s.RangeVersion(ctx, v, in)
	if err != nil {
		return err
	}
	e.Response.Header().Set("ETag", `"`+version+`"`)
	e.Response.Header().Set("Cache-Control", "private, no-cache")
	if inm := e.Request.Header.Get("If-None-Match"); inm != "" && etagMatches(inm, version) {
		return e.NoContent(http.StatusNotModified)
	}
	res, err := s.Range(ctx, v, in)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, res)
}

func (s *Service) getObject(e *core.RequestEvent, v visibility.Viewer) error {
	ctx := e.Request.Context()
	ov, ok, err := s.openObject(ctx, v, e.Request.PathValue("id"))
	if err != nil {
		return err
	}
	if !ok {
		return apiNotFound("Event")
	}
	f, err := s.facts()
	if err != nil {
		return err
	}
	root, err := contentline.Parse(ov.Obj.Data)
	if err != nil {
		return err
	}
	oj, err := s.objectJSON(v, ov, root, f.TZ)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, oj)
}

func (s *Service) statusHandler(e *core.RequestEvent, v visibility.Viewer) error {
	q := e.Request.URL.Query()
	var people []string
	if p := q.Get("people"); p != "" {
		people = strings.Split(p, ",")
	}
	f, err := s.facts()
	if err != nil {
		return err
	}
	if _, _, _, err := f.parseWindow(q.Get("from"), q.Get("to"), ""); err != nil {
		return err
	}
	st, err := s.Status(e.Request.Context(), v, q.Get("from"), q.Get("to"), people, q.Get("family") == "1")
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, st)
}

func (s *Service) birthdaysHandler(e *core.RequestEvent, v visibility.Viewer) error {
	q := e.Request.URL.Query()
	f, err := s.facts()
	if err != nil {
		return err
	}
	now := Now().In(f.TZ)
	from := recur.Date{Year: now.Year(), Month: now.Month(), Day: now.Day()}
	to := dateOf(now.AddDate(0, 0, 42))
	if x := q.Get("from"); x != "" {
		if from, err = parseDate(x); err != nil {
			return &RangeError{"from", err.Error()}
		}
	}
	if x := q.Get("to"); x != "" {
		if to, err = parseDate(x); err != nil {
			return &RangeError{"to", err.Error()}
		}
	}
	if n := dayCount(from, to); n <= 0 || n > 400 {
		return &RangeError{"to", "the window must be 1 to 400 days"}
	}
	out, err := s.Birthdays(e.Request.Context(), v, from, to)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func dateOf(t time.Time) recur.Date {
	return recur.Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

func (s *Service) searchHandler(e *core.RequestEvent, v visibility.Viewer) error {
	q := e.Request.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	p := SearchParams{Q: q.Get("q"), When: q.Get("when"), Limit: limit, Cursor: q.Get("cursor")}
	f, err := s.facts()
	if err != nil {
		return err
	}
	// from and to are days in the household's zone; to is the day after the last one searched, as in the range.
	if x := q.Get("from"); x != "" {
		d, err := parseDate(x)
		if err != nil {
			return &RangeError{"from", err.Error()}
		}
		p.From = atMidnight(d, f.TZ)
	}
	if x := q.Get("to"); x != "" {
		d, err := parseDate(x)
		if err != nil {
			return &RangeError{"to", err.Error()}
		}
		p.To = atMidnight(d, f.TZ)
	}
	if !p.From.IsZero() && !p.To.IsZero() && !p.From.Before(p.To) {
		return &RangeError{"to", "must be after from"}
	}
	out, err := s.Search(e.Request.Context(), v, p)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) createEvent(e *core.RequestEvent, v visibility.Viewer) error {
	var in CreateInput
	if err := bind(e, &in); err != nil {
		return err
	}
	out, err := s.Create(e.Request.Context(), v, in)
	if err != nil {
		return err
	}
	if guestsOf(&out.Object) {
		s.told(e.Request.Context(), v, nil, &out.Object, false)
	}
	return e.JSON(http.StatusCreated, out)
}

func (s *Service) patchEvent(e *core.RequestEvent, v visibility.Viewer) error {
	var in PatchInput
	if err := bind(e, &in); err != nil {
		return err
	}
	ctx, id := e.Request.Context(), e.Request.PathValue("id")
	before := s.beforeWrite(ctx, v, id)
	out, err := s.Patch(ctx, v, id, in, e.Request.Header.Get("If-Match"))
	if err != nil {
		return err
	}
	if in.Scope != scopeOccurrence && in.Scope != scopeFollowing && (guestsOf(before) || guestsOf(&out.Object)) {
		s.told(ctx, v, before, &out.Object, false) // a change is only mailed when the client asks (POST invitations, update)
	}
	return e.JSON(http.StatusOK, out)
}

func (s *Service) deleteEvent(e *core.RequestEvent, v visibility.Viewer) error {
	q := e.Request.URL.Query()
	ctx, id := e.Request.Context(), e.Request.PathValue("id")
	before := s.beforeWrite(ctx, v, id)
	err := s.remove(ctx, v, id, q.Get("scope"), q.Get("recurrenceId"), e.Request.Header.Get("If-Match"), q.Get("keep") != "0")
	if err != nil {
		return err
	}
	// notify=0 deletes without telling the guests ("Delete without telling" in the panel).
	if guestsOf(before) && q.Get("notify") != "0" {
		if _, gone := s.Object(ctx, v, id); gone != nil {
			s.told(ctx, v, before, nil, false)
		}
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) listDeleted(e *core.RequestEvent, v visibility.Viewer) error {
	out, err := s.RecentlyDeleted(e.Request.Context(), v)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, map[string]any{"events": out})
}

func (s *Service) restoreDeleted(e *core.RequestEvent, v visibility.Viewer) error {
	out, err := s.Restore(e.Request.Context(), v, e.Request.PathValue("id"))
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, map[string]any{"object": out})
}

func (s *Service) restoreEvent(e *core.RequestEvent, v visibility.Viewer) error {
	out, err := s.RestoreObject(e.Request.Context(), v, e.Request.PathValue("id"))
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, map[string]any{"object": out})
}

func (s *Service) forgetDeleted(e *core.RequestEvent, v visibility.Viewer) error {
	if err := s.ForgetDeleted(e.Request.Context(), v, e.Request.PathValue("id")); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}
