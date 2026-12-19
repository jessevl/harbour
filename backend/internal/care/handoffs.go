// @file handoffs.go
// @description The handoff endpoints (docs/api/care.md, "Changing a day"): marks that change a leg (I'll do it, a new time, "Who?"), stored handoffs for events, and the check-in ("I have them") with its undo.
// Used by: routes.go; asks.go uses putMark and legDate.
//
// A leg's key says its date (`r:<rule>:<date>:drop`, `x:<handoff>:<date>`), so a mark is written with the date of its leg
// and the marks table is indexed by date. A helper may check in only legs that are theirs.
package care

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/engine"
	"harbour/internal/care/model"
	"harbour/internal/household"
	"harbour/internal/visibility"
)

// legDate is the date inside a leg key ("r:<rule>:2026-11-09:drop"), "" for a malformed key.
func legDate(leg string) model.Date {
	parts := strings.Split(leg, ":")
	if len(parts) < 3 {
		return ""
	}
	d := model.Date(parts[2])
	if !validDate(d) {
		return ""
	}
	return d
}

func sharesLeg(a, b []string) bool {
	for _, x := range a {
		if containsStr(b, x) {
			return true
		}
	}
	return false
}

// dayHandoffs is the day's handoffs, computed over the date alone.
func dayHandoffs(w *World, d model.Date) []model.Handoff { return engine.Day(w.In, d).Handoffs }

// putMark writes a mark for a leg, merged onto the one that exists: fields the new mark leaves empty are kept.
func putMark(app core.App, date model.Date, m model.Mark, ask string) error {
	var rec *core.Record
	recs := []*core.Record{}
	if err := app.RecordQuery(tMarks).AndWhere(dbx.NewExp("`leg` = {:leg}", dbx.Params{"leg": m.Leg})).All(&recs); err != nil {
		return err
	}
	merged := m
	if len(recs) > 0 {
		rec = recs[0]
		old := markOf(rec)
		if !m.PersonSet {
			merged.Person, merged.PersonSet = old.Person, old.PersonSet
		}
		if m.Time == "" {
			merged.Time = old.Time
		}
		if m.State == "" {
			merged.State, merged.At, merged.By = old.State, old.At, old.By
		}
		if ask == "" {
			ask = rec.GetString("ask")
		}
	} else {
		var err error
		if rec, err = newRecord(app, tMarks); err != nil {
			return err
		}
	}
	setMark(rec, date, merged, ask)
	return app.Save(rec)
}

// clearDone removes a check-in from a leg; a mark left with nothing in it goes.
func clearDone(app core.App, leg string) error {
	recs := []*core.Record{}
	if err := app.RecordQuery(tMarks).AndWhere(dbx.NewExp("`leg` = {:leg} AND `state` = 'done'", dbx.Params{"leg": leg})).All(&recs); err != nil {
		return err
	}
	for _, rec := range recs {
		m := markOf(rec)
		if !m.PersonSet && m.Time == "" {
			if err := app.Delete(rec); err != nil {
				return err
			}
			continue
		}
		rec.Set("state", "")
		rec.Set("at", "")
		rec.Set("doneBy", "")
		if err := app.Save(rec); err != nil {
			return err
		}
	}
	return nil
}

// legsOf reads and checks the legs of a request: every key has a date, and all of them are within a few days.
func legsOf(legs []string) ([]model.Date, *routerErr) {
	if len(legs) == 0 {
		return nil, badField("legs", "name at least one leg")
	}
	var dates []model.Date
	for _, l := range legs {
		d := legDate(l)
		if d == "" {
			return nil, badField("legs", "not a leg key: "+l)
		}
		dates = append(dates, d)
	}
	return dates, nil
}

func (s *Service) viewerDay(ctx context.Context, e *core.RequestEvent, d model.Date) (model.DayView, error) {
	w, err := s.load(ctx, nil, d.AddDays(-366), d.AddDays(366))
	if err != nil {
		return model.DayView{}, err
	}
	return visibility.RedactCare(visibility.ViewerOf(e.Auth), engine.Day(w.In, d)), nil
}

func (s *Service) patchHandoffs(e *core.RequestEvent) error {
	p, err := adult(e)
	if err != nil {
		return err
	}
	var raw map[string]json.RawMessage
	if err := e.BindBody(&raw); err != nil {
		return badField("body", "must be JSON")
	}
	var legs []string
	_ = json.Unmarshal(raw["legs"], &legs)
	dates, bad := legsOf(legs)
	if bad != nil {
		return bad
	}
	m := model.Mark{}
	if v, ok := raw["by"]; ok {
		m.PersonSet = true
		if string(v) != "null" {
			if err := json.Unmarshal(v, &m.Person); err != nil {
				return badField("by", "must be a person id or null")
			}
		}
	}
	if v, ok := raw["time"]; ok {
		var t model.Time
		if json.Unmarshal(v, &t) != nil || !validTime(t) {
			return badField("time", "must be a time, HH:MM")
		}
		m.Time = t
	}
	if !m.PersonSet && m.Time == "" {
		return badField("body", `give "by" or "time"`)
	}
	if m.Person != "" {
		if r := s.roleOf(e.Request.Context(), m.Person); r != model.RoleAdult && r != model.RoleContact {
			return badField("by", "must be an adult of the household or a contact in the Family book")
		}
	}
	err = s.app.RunInTransaction(func(tx core.App) error {
		for i, leg := range legs {
			mm := m
			mm.Leg = leg
			if err := putMark(tx, dates[i], mm, ""); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fail(e, err)
	}
	s.publish(dates[0], dates[len(dates)-1])
	day, err := s.viewerDay(e.Request.Context(), e, dates[0])
	if err != nil {
		return fail(e, err)
	}
	_ = p
	return e.JSON(http.StatusOK, day)
}

// handoffBody is the body of POST /api/care/handoffs.
type handoffBody struct {
	Date     model.Date `json:"date"`
	Weekday  int        `json:"weekday"`
	Start    model.Date `json:"start"`
	End      model.Date `json:"end"`
	Time     model.Time `json:"time"`
	Kind     string     `json:"kind"`
	Children []string   `json:"children"`
	By       model.Who  `json:"by"`
	Event    string     `json:"event"`
}

func (s *Service) createHandoff(e *core.RequestEvent) error {
	p, err := adult(e)
	if err != nil {
		return err
	}
	var b handoffBody
	if err := e.BindBody(&b); err != nil {
		return badField("body", "must be JSON")
	}
	switch {
	case b.Date != "" && b.Weekday != 0:
		return badField("date", "give a date or a weekday with start, not both")
	case b.Date != "":
		if !validDate(b.Date) {
			return badField("date", "must be a date, YYYY-MM-DD")
		}
	case b.Weekday != 0:
		if b.Weekday < 1 || b.Weekday > 7 || !validDate(b.Start) || (b.End != "" && (!validDate(b.End) || b.End < b.Start)) {
			return badField("weekday", "a weekly handoff needs a weekday 1 to 7, a start date and, optionally, an end on or after it")
		}
	default:
		return badField("date", "give a date, or a weekday with start")
	}
	if !validTime(b.Time) {
		return badField("time", "must be a time, HH:MM")
	}
	if b.Kind != "drop" && b.Kind != "pick" {
		return badField("kind", `must be "drop" or "pick"`)
	}
	if len(b.Children) == 0 {
		return badField("children", "name at least one child")
	}
	for _, c := range b.Children {
		if r, err := s.app.FindRecordById("users", c); err != nil || r.GetString("role") != "kid" {
			return badField("children", "must be kids of the household")
		}
	}
	if b.By != "" {
		if r := s.roleOf(e.Request.Context(), string(b.By)); r != model.RoleAdult && r != model.RoleContact {
			return badField("by", "must be an adult of the household or a contact in the Family book")
		}
	}
	var h model.StoredHandoff
	err = s.app.RunInTransaction(func(tx core.App) error {
		rec, err := newRecord(tx, tHandoffs)
		if err != nil {
			return err
		}
		h = model.StoredHandoff{Date: b.Date, Weekday: b.Weekday, Start: b.Start, End: b.End, Time: b.Time, Kind: b.Kind, Children: b.Children, By: b.By, Event: b.Event}
		setHandoff(rec, h, p.ID)
		if err := tx.Save(rec); err != nil {
			return err
		}
		h.ID = rec.Id
		return nil
	})
	if err != nil {
		return fail(e, err)
	}
	from := b.Date
	if from == "" {
		from = b.Start
	}
	to := b.Date
	if to == "" {
		to = b.End
	}
	s.publish(from, to, append(append([]string{}, b.Children...), string(b.By))...)
	return e.JSON(http.StatusCreated, h)
}

func (s *Service) deleteHandoff(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	rec, err := s.app.FindRecordById(tHandoffs, e.Request.PathValue("id"))
	if err != nil {
		return notFound("Handoff")
	}
	h := handoffOf(rec)
	err = s.app.RunInTransaction(func(tx core.App) error {
		if err := updateWhere(tx, tMarks, "`leg` LIKE {:p}", dbx.Params{"p": "x:" + rec.Id + ":%"}, func(r *core.Record) { _ = tx.Delete(r) }); err != nil {
			return err
		}
		return tx.Delete(rec)
	})
	if err != nil {
		return fail(e, err)
	}
	from, to := h.Date, h.Date
	if from == "" {
		from, to = h.Start, h.End
	}
	s.publish(from, to, h.Children...)
	return e.NoContent(http.StatusNoContent)
}

// legsBody is the body of the check-in endpoints.
type legsBody struct {
	Legs []string `json:"legs"`
	// At is when the check-in happened (RFC 3339), sent by a phone that was offline; empty means now.
	At string `json:"at"`
}

const (
	// checkInMaxAge is how far back a queued check-in may be stamped.
	checkInMaxAge = 12 * time.Hour
	// checkInSkew is the clock difference between a phone and the server that is not yet "in the future".
	checkInSkew = time.Minute
)

// checkInTime is the instant a check-in is stamped with: `at` when the phone sent one (within the last 12 hours and
// not in the future), otherwise now.
func checkInTime(at string, now time.Time) (time.Time, error) {
	if at == "" {
		return now, nil
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return now, badField("at", "must be a time like 2026-11-11T07:42:00Z")
	}
	if t.After(now.Add(checkInSkew)) {
		return now, badField("at", "must not be in the future")
	}
	if t.Before(now.Add(-checkInMaxAge)) {
		return now, badField("at", "must be within the last 12 hours")
	}
	if t.After(now) {
		t = now
	}
	return t, nil
}

func (s *Service) checkIn(e *core.RequestEvent) error {
	p, err := adult(e)
	if err != nil {
		return err
	}
	var b legsBody
	if err := e.BindBody(&b); err != nil {
		return badField("body", "must be JSON")
	}
	dates, bad := legsOf(b.Legs)
	if bad != nil {
		return bad
	}
	ctx := e.Request.Context()
	w, err := s.load(ctx, nil, dates[0].AddDays(-1), dates[len(dates)-1].AddDays(1))
	if err != nil {
		return fail(e, err)
	}
	var children []string
	var kind string
	var at model.Time
	known := map[string]bool{}
	for _, d := range dates {
		for _, h := range dayHandoffs(w, d) {
			for _, leg := range h.Legs {
				if containsStr(b.Legs, leg) {
					known[leg] = true
					children = append(children, h.Children...)
					kind = h.Kind
				}
			}
		}
	}
	for _, leg := range b.Legs {
		if !known[leg] {
			return notFound("Handoff")
		}
	}
	when, err := checkInTime(b.At, s.deps.Now())
	if err != nil {
		return err
	}
	at = model.Time(when.In(w.Zone).Format("15:04"))
	// A replay of a check-in the server already holds (the answer was lost on the way back) is not told again.
	fresh := false
	for _, leg := range b.Legs {
		recs := []*core.Record{}
		if err := s.app.RecordQuery(tMarks).AndWhere(dbx.NewExp("`leg` = {:leg} AND `state` = 'done' AND `doneBy` = {:by}", dbx.Params{"leg": leg, "by": p.ID})).All(&recs); err != nil {
			return fail(e, err)
		}
		if len(recs) == 0 {
			fresh = true
		}
	}
	err = s.app.RunInTransaction(func(tx core.App) error {
		for i, leg := range b.Legs {
			if err := putMark(tx, dates[i], model.Mark{Leg: leg, State: model.MarkDone, At: at, By: p.ID}, ""); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fail(e, err)
	}
	s.publish(dates[0], dates[len(dates)-1], append(children, p.ID)...)
	if fresh {
		s.tellAdultsCheckIn(ctx, w, p, children, kind, at)
	}
	day, err := s.viewerDay(ctx, e, dates[0])
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, day)
}

// tellAdultsCheckIn tells the adults, except the one who checked in ("Oma has Nina and Tim, 12:34").
func (s *Service) tellAdultsCheckIn(ctx context.Context, w *World, who *household.Person, children []string, kind string, at model.Time) {
	unique := []string{}
	for _, c := range children {
		if !containsStr(unique, c) {
			unique = append(unique, c)
		}
	}
	verb := "has"
	if kind == "drop" {
		verb = "dropped off"
	}
	body := w.name(who.ID) + " " + verb + " " + w.names(unique) + ", " + string(at)
	for _, r := range w.Records {
		if r.GetString("role") == model.RoleAdult && r.Id != who.ID && r.Email() != "" {
			_, _ = s.deps.Notifier.Notify(ctx, r.Id, Notification{Kind: NoticeCheckIn, Title: body, Body: body, URL: "/calendar", Tag: "checkin"})
		}
	}
}

func (s *Service) undoCheckIn(e *core.RequestEvent) error {
	p, err := adult(e)
	if err != nil {
		return err
	}
	var b legsBody
	if err := e.BindBody(&b); err != nil {
		return badField("body", "must be JSON")
	}
	dates, bad := legsOf(b.Legs)
	if bad != nil {
		return bad
	}
	err = s.app.RunInTransaction(func(tx core.App) error {
		for _, leg := range b.Legs {
			if err := clearDone(tx, leg); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fail(e, err)
	}
	s.publish(dates[0], dates[len(dates)-1], p.ID)
	return e.NoContent(http.StatusNoContent)
}
