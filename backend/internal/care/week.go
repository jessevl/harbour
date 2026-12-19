// @file week.go
// @description GET and PUT /api/care/settings, GET /api/care/week, /day and /plan: the week of blocks and handoffs, one day with its panel and gaps, and the usual week (docs/api/care.md).
// Used by: routes.go.
//
// The week's version (also its ETag) hashes every input of the week for this viewer, so a 304 can never hide a change.
// Kids get their own blocks and handoffs through visibility.RedactCare; helpers and guests are refused.
package care

import (
	"encoding/json"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/engine"
	"harbour/internal/care/model"
	"harbour/internal/household"
	"harbour/internal/visibility"
)

// memberOnly lets adults and kids in; helpers and guests are refused.
func memberOnly(e *core.RequestEvent) (*household.Person, error) {
	return household.Require(e, household.RoleAdult, household.RoleKid)
}

func (s *Service) getSettings(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	set, _, err := s.readSettings()
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, set)
}

func (s *Service) putSettings(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	var body Settings
	if err := e.BindBody(&body); err != nil {
		return badField("body", "must be the settings as JSON")
	}
	d := body.Day
	if !validTime(d.Start) || !validTime(d.Midday) || !validTime(d.End) || !(d.Start < d.Midday && d.Midday < d.End) {
		return badField("day", "start, midday and end must be times in that order")
	}
	if len(d.Weekdays) == 0 {
		return badField("day", "needs at least one weekday")
	}
	for _, wd := range d.Weekdays {
		if wd < 1 || wd > 7 {
			return badField("day", "weekdays are 1 (Monday) to 7")
		}
	}
	if body.Children == nil {
		body.Children = []string{}
	}
	for _, c := range body.Children {
		rec, err := s.app.FindRecordById("users", c)
		if err != nil || rec.GetString("role") != "kid" {
			return badField("children", "must be kids of the household")
		}
	}
	_, h, err := s.readSettings()
	if err != nil {
		return fail(e, err)
	}
	all := map[string]any{}
	if text := h.GetString("settings"); text != "" {
		_ = json.Unmarshal([]byte(text), &all)
	}
	if all == nil {
		all = map[string]any{}
	}
	all["care"] = map[string]any{"day": d, "children": body.Children}
	if body.TermCalendar != "" {
		all["termCalendar"] = body.TermCalendar
	}
	h.Set("settings", all)
	if err := s.app.Save(h); err != nil {
		return fail(e, err)
	}
	s.publish(model.Date(""), model.Date(""))
	set, _, err := s.readSettings()
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, set)
}

func (s *Service) getWeek(e *core.RequestEvent) error {
	if _, err := memberOnly(e); err != nil {
		return err
	}
	_, h, err := s.readSettings()
	if err != nil {
		return fail(e, err)
	}
	w0 := model.DateOf(s.deps.Now().In(s.zone(h)))
	from, err := queryDate(e, "from", w0)
	if err != nil {
		return err
	}
	// The week starts on the household's first day (Monday or Sunday); A and B weeks still count from Mondays.
	first := household.WeekStart(h)
	start := from.WeekStart(first)
	to := start.AddDays(6)
	if next := w0.WeekStart(first).AddDays(13); next > to {
		to = next
	}
	ctx := e.Request.Context()
	salt := "week|" + string(start) + "|" + string(w0) + "|" + e.Auth.Id
	// The version comes from the inputs' stamp, before anything is loaded: a caller that has the answer gets 304 at once.
	cheap, err := s.stampOf(ctx, e.Auth, salt, start, to)
	if err == nil && matchesETag(e, cheap) {
		return notModified(e, cheap)
	}
	w, err2 := s.load(ctx, e.Auth, start, to)
	if err2 != nil {
		return fail(e, err2)
	}
	wk := engine.Week(w.In, start)
	wk.Version = cheap
	if err != nil {
		wk.Version = version(w.In, salt)
	}
	wk = visibility.RedactCareWeek(visibility.ViewerOf(e.Auth), wk)
	return etagged(e, wk.Version, wk)
}

func (s *Service) getDay(e *core.RequestEvent) error {
	if _, err := memberOnly(e); err != nil {
		return err
	}
	today, err := s.today()
	if err != nil {
		return fail(e, err)
	}
	d, err := queryDate(e, "date", today)
	if err != nil {
		return err
	}
	w, err := s.load(e.Request.Context(), nil, d.AddDays(-366), d.AddDays(366))
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, visibility.RedactCare(visibility.ViewerOf(e.Auth), engine.Day(w.In, d)))
}

func (s *Service) getPlan(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	today, err := s.today()
	if err != nil {
		return fail(e, err)
	}
	asOf, err := queryDate(e, "date", today)
	if err != nil {
		return err
	}
	w, err := s.load(e.Request.Context(), nil, asOf.AddDays(-30), asOf.AddDays(400))
	if err != nil {
		return fail(e, err)
	}
	plan := engine.Plan(w.In, asOf)
	// The side of the plan the engine cannot know: rules and drafts, as the API carries them.
	rules, drafts := []ruleJSON{}, []ruleJSON{}
	var recs []*core.Record
	if err := s.app.RecordQuery(tRules).OrderBy("rowid ASC").All(&recs); err != nil {
		return fail(e, err)
	}
	for _, r := range recs {
		view := ruleView(r)
		switch {
		case ruleOf(r).Draft:
			drafts = append(drafts, view)
		case ruleOf(r).End == "" || ruleOf(r).End >= asOf:
			rules = append(rules, view)
		}
	}
	return e.JSON(http.StatusOK, map[string]any{
		"usual": plan.Usual, "weeks": plan.Weeks, "careDaysPerWeek": plan.CareDaysPerWeek, "helperDays": plan.HelperDays,
		"nextAway": plan.NextAway, "away": plan.Away, "places": plan.Places, "rules": rules, "drafts": drafts,
	})
}

// today is the household's date today.
func (s *Service) today() (model.Date, error) {
	_, h, err := s.readSettings()
	if err != nil {
		return "", err
	}
	return model.DateOf(s.deps.Now().In(s.zone(h))), nil
}
