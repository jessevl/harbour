// @file places.go
// @description Places (schools, pre-school groups, daycare, after-school care), their closed days and closures: docs/api/care.md "Places" and "Closures".
// Used by: routes.go; gaps and the findings code use closureView.
//
// A place's closed days come from where `closed` says (its calendar, the term calendar, another place) and from the
// closures people add; the manual days kept on the place itself (`closed.days`) count as its calendar's. Kids read a
// place's name, kind, card and pick-up note only.
package care

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/engine"
	"harbour/internal/care/kinds"
	"harbour/internal/care/model"
	"harbour/internal/household"
)

// PlaceClosed is the `closed` object of a place.
type PlaceClosed struct {
	Calendar     string        `json:"calendar"`
	TermCalendar bool          `json:"termCalendar"`
	Like         string        `json:"like"`
	Days         []model.Range `json:"days"`
}

// PlaceJSON is a place as the API carries it.
type PlaceJSON struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	Kind         string               `json:"kind"`
	Card         string               `json:"card"`
	Children     []string             `json:"children"`
	Hours        []model.OpeningHours `json:"hours"`
	Closed       PlaceClosed          `json:"closed"`
	Site         string               `json:"site"`
	CollectsFrom string               `json:"collectsFrom"`
	Group        string               `json:"group"`
	Leader       string               `json:"leader"`
	PickupNote   string               `json:"pickupNote"`
	Mail         string               `json:"mail"`
	InvoicesTo   string               `json:"invoicesTo"`
	ExtraDays    *model.ExtraDays     `json:"extraDays"`
	NextClosed   *model.Range         `json:"nextClosed"`
}

func placeView(r *core.Record, next *model.Range) PlaceJSON {
	p := placeOf(r)
	v := PlaceJSON{
		ID: r.Id, Name: p.Name, Kind: p.Kind, Card: r.GetString("card"), Children: nonNilStrings(p.Children), Hours: p.Hours,
		Closed: PlaceClosed{Calendar: r.GetString("closedCalendar"), TermCalendar: p.Closed.TermCalendar, Like: p.Closed.Like, Days: p.Closed.Days},
		Site:   p.Site, CollectsFrom: p.CollectsFrom, Group: p.Group, Leader: p.Leader, PickupNote: p.PickupNote, Mail: p.Mail,
		InvoicesTo: r.GetString("invoicesTo"), ExtraDays: p.ExtraDays, NextClosed: next,
	}
	return v
}

func setPlace(rec *core.Record, v PlaceJSON) {
	rec.Set("name", v.Name)
	rec.Set("kind", v.Kind)
	rec.Set("card", v.Card)
	rec.Set("children", nonNilStrings(v.Children))
	rec.Set("hours", v.Hours)
	rec.Set("closedCalendar", v.Closed.Calendar)
	rec.Set("closedTerm", v.Closed.TermCalendar)
	rec.Set("closedLike", v.Closed.Like)
	rec.Set("closedDays", v.Closed.Days)
	rec.Set("site", v.Site)
	rec.Set("collectsFrom", v.CollectsFrom)
	rec.Set("groupName", v.Group)
	rec.Set("leader", v.Leader)
	rec.Set("pickupNote", v.PickupNote)
	rec.Set("mail", v.Mail)
	rec.Set("invoicesTo", v.InvoicesTo)
	rec.Set("extraDays", v.ExtraDays)
}

func (s *Service) validatePlace(v *PlaceJSON, self string) error {
	if v.Name == "" {
		return badField("name", "a place needs a name")
	}
	if k, ok := kinds.Lookup(v.Kind); !ok || !k.PlaceKind {
		return badField("kind", "must be school, pre, day or bso")
	}
	for i, h := range v.Hours {
		if len(h.Weekdays) == 0 || !validTime(h.From) || !validTime(h.To) || h.From >= h.To {
			return badField("hours", "row "+itoa(i+1)+" needs weekdays and a from before a to")
		}
	}
	for _, c := range v.Children {
		if r, err := s.app.FindRecordById("users", c); err != nil || r.GetString("role") != "kid" {
			return badField("children", "must be kids of the household")
		}
	}
	for field, id := range map[string]string{"closed.like": v.Closed.Like, "site": v.Site, "collectsFrom": v.CollectsFrom} {
		if id == "" {
			continue
		}
		if id == self {
			return badField(field, "a place cannot refer to itself")
		}
		if _, err := s.app.FindRecordById(tPlaces, id); err != nil {
			return badField(field, "must be another place")
		}
	}
	if v.Closed.Calendar != "" {
		if _, err := s.store.Collection(context.Background(), v.Closed.Calendar); err != nil {
			return badField("closed.calendar", "must be a calendar")
		}
	}
	for _, d := range v.Closed.Days {
		if !validDate(d.From) || !validDate(d.To) || d.To < d.From {
			return badField("closed.days", "each day needs a from and a to date, in order")
		}
	}
	if x := v.ExtraDays; x != nil && (!validTime(x.From) || !validTime(x.To) || x.From >= x.To) {
		return badField("extraDays", "needs from and to times, in order, and a price in words")
	}
	return nil
}

// placeViews lists the places with their next closed day (one engine pass over the coming year).
func (s *Service) placeViews(e *core.RequestEvent) ([]PlaceJSON, error) {
	var recs []*core.Record
	if err := s.app.RecordQuery(tPlaces).OrderBy("rowid ASC").All(&recs); err != nil {
		return nil, err
	}
	today, err := s.today()
	if err != nil {
		return nil, err
	}
	next := map[string]*model.Range{}
	if len(recs) > 0 {
		w, err := s.load(e.Request.Context(), nil, today, today.AddDays(400))
		if err != nil {
			return nil, err
		}
		for _, pp := range engine.Plan(w.In, today).Places {
			next[pp.Place] = pp.NextClosed
		}
	}
	out := make([]PlaceJSON, 0, len(recs))
	for _, r := range recs {
		out = append(out, placeView(r, next[r.Id]))
	}
	return out, nil
}

func (s *Service) listPlaces(e *core.RequestEvent) error {
	p, err := memberOnly(e)
	if err != nil {
		return err
	}
	views, err := s.placeViews(e)
	if err != nil {
		return fail(e, err)
	}
	if p.Role == household.RoleKid {
		small := make([]map[string]any, 0, len(views))
		for _, v := range views {
			small = append(small, map[string]any{"id": v.ID, "name": v.Name, "kind": v.Kind, "card": v.Card, "pickupNote": v.PickupNote})
		}
		return e.JSON(http.StatusOK, small)
	}
	return e.JSON(http.StatusOK, views)
}

func (s *Service) createPlace(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	var v PlaceJSON
	if err := e.BindBody(&v); err != nil {
		return badField("body", "must be a place as JSON")
	}
	v.ID = ""
	if err := s.validatePlace(&v, ""); err != nil {
		return err
	}
	rec, err := newRecord(s.app, tPlaces)
	if err != nil {
		return fail(e, err)
	}
	setPlace(rec, v)
	if err := s.app.Save(rec); err != nil {
		return fail(e, err)
	}
	s.publish("", "")
	return e.JSON(http.StatusCreated, placeView(rec, nil))
}

func (s *Service) patchPlace(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	rec, err := s.app.FindRecordById(tPlaces, e.Request.PathValue("id"))
	if err != nil {
		return notFound("Place")
	}
	cur, _ := json.Marshal(placeView(rec, nil))
	merged := map[string]json.RawMessage{}
	_ = json.Unmarshal(cur, &merged)
	var patch map[string]json.RawMessage
	if err := e.BindBody(&patch); err != nil {
		return badField("body", "must be JSON")
	}
	for k, v := range patch {
		if k != "id" && k != "nextClosed" {
			merged[k] = v
		}
	}
	raw, _ := json.Marshal(merged)
	var v PlaceJSON
	if err := json.Unmarshal(raw, &v); err != nil {
		return badField("body", "has a field of the wrong type")
	}
	v.ID = rec.Id
	if err := s.validatePlace(&v, rec.Id); err != nil {
		return err
	}
	setPlace(rec, v)
	if err := s.app.Save(rec); err != nil {
		return fail(e, err)
	}
	s.publish("", "")
	return e.JSON(http.StatusOK, placeView(rec, nil))
}

func (s *Service) deletePlace(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	rec, err := s.app.FindRecordById(tPlaces, e.Request.PathValue("id"))
	if err != nil {
		return notFound("Place")
	}
	if n, err := s.app.CountRecords(tRules, dbx.HashExp{"place": rec.Id}); err != nil {
		return fail(e, err)
	} else if n > 0 {
		return conflict("This place is still used by the plan.", map[string]any{"table": tRules})
	}
	if err := s.app.Delete(rec); err != nil {
		return fail(e, err)
	}
	s.publish("", "")
	return e.NoContent(http.StatusNoContent)
}

// ClosedDay is one entry of GET /api/care/places/{id}/closed.
type ClosedDay struct {
	From    model.Date `json:"from"`
	To      model.Date `json:"to"`
	Label   string     `json:"label"`
	Source  string     `json:"source"`
	Closure string     `json:"closure,omitempty"`
}

func (s *Service) placeClosed(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	rec, err := s.app.FindRecordById(tPlaces, e.Request.PathValue("id"))
	if err != nil {
		return notFound("Place")
	}
	today, err := s.today()
	if err != nil {
		return fail(e, err)
	}
	from, err := queryDate(e, "from", today)
	if err != nil {
		return err
	}
	to, err := queryDate(e, "to", from.AddDays(365))
	if err != nil {
		return err
	}
	w, err := s.load(e.Request.Context(), nil, from, to)
	if err != nil {
		return fail(e, err)
	}
	var out []ClosedDay
	add := func(rs []model.Range, source string) {
		for _, r := range rs {
			if r.To >= from && r.From <= to {
				out = append(out, ClosedDay{From: r.From, To: r.To, Label: r.Label, Source: source})
			}
		}
	}
	for _, p := range w.In.Places {
		switch {
		case p.ID == rec.Id:
			add(p.Closed.Days, "calendar")
			if p.Closed.TermCalendar {
				add(w.In.TermCalendar, "term")
			}
			for _, o := range w.In.Places {
				if o.ID == p.Closed.Like {
					add(o.Closed.Days, "like")
					if o.Closed.TermCalendar {
						add(w.In.TermCalendar, "like")
					}
				}
			}
		}
	}
	like := ""
	for _, p := range w.In.Places {
		if p.ID == rec.Id {
			like = p.Closed.Like
		}
	}
	for _, c := range w.In.Closures {
		switch {
		case c.Place == rec.Id:
			out = append(out, ClosedDay{From: c.From, To: c.To, Label: c.Label, Source: "closure", Closure: c.ID})
		case like != "" && c.Place == like:
			out = append(out, ClosedDay{From: c.From, To: c.To, Label: c.Label, Source: "like"})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].From < out[j].From })
	if out == nil {
		out = []ClosedDay{}
	}
	return e.JSON(http.StatusOK, out)
}

// ClosureJSON is a closure as the API carries it.
type ClosureJSON struct {
	ID        string          `json:"id"`
	Place     string          `json:"place"`
	From      model.Date      `json:"from"`
	To        model.Date      `json:"to"`
	Times     *model.TimeSpan `json:"times"`
	AllGroups bool            `json:"allGroups"`
	Label     string          `json:"label"`
}

func closureView(r *core.Record) ClosureJSON {
	c := closureOf(r)
	return ClosureJSON{ID: r.Id, Place: c.Place, From: c.From, To: c.To, Times: c.Times, AllGroups: c.AllGroups, Label: c.Label}
}

func (s *Service) createClosure(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	var v ClosureJSON
	if err := e.BindBody(&v); err != nil {
		return badField("body", "must be a closure as JSON")
	}
	if _, err := s.app.FindRecordById(tPlaces, v.Place); err != nil {
		return badField("place", "must be a place")
	}
	if !validDate(v.From) {
		return badField("from", "must be a date, YYYY-MM-DD")
	}
	if v.To == "" {
		v.To = v.From
	}
	if !validDate(v.To) || v.To < v.From {
		return badField("to", "must be a date on or after from")
	}
	if t := v.Times; t != nil && (!validTime(t.From) || !validTime(t.To) || t.From >= t.To) {
		return badField("times", "needs a from time before a to time")
	}
	rec, err := newRecord(s.app, tClosures)
	if err != nil {
		return fail(e, err)
	}
	setClosure(rec, model.Closure{Place: v.Place, From: v.From, To: v.To, Times: v.Times, AllGroups: v.AllGroups, Label: v.Label})
	if err := s.app.Save(rec); err != nil {
		return fail(e, err)
	}
	s.publish(v.From, v.To)
	return e.JSON(http.StatusCreated, closureView(rec))
}

func (s *Service) deleteClosure(e *core.RequestEvent) error {
	if _, err := adult(e); err != nil {
		return err
	}
	rec, err := s.app.FindRecordById(tClosures, e.Request.PathValue("id"))
	if err != nil {
		return notFound("Closure")
	}
	c := closureOf(rec)
	if err := s.app.Delete(rec); err != nil {
		return fail(e, err)
	}
	s.publish(c.From, c.To)
	return e.NoContent(http.StatusNoContent)
}
