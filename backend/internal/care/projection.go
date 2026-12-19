// @file projection.go
// @description The Care calendar: the computed `care` collection of the family space, one transparent VEVENT per block from 14 days back to 120 ahead, redacted for the viewer, read-only over CalDAV and in /api/calendar/range. The drop-offs and pick-ups are ordinary events on the Family calendar (plansync.go), not here.
// Used by: internal/server (store.RegisterComputed("care", svc.Projection())).
//
// Nothing is stored. The version is a hash of the engine's inputs plus today's date, so the sync token changes on
// every change and once a day; an object's ETag hashes its text, which is a function of its inputs only (DTSTAMP is
// the object's own date, never "now"), so unchanged objects keep their ETags.
package care

import (
	"context"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/care/engine"
	"harbour/internal/care/kinds"
	"harbour/internal/care/model"
	"harbour/internal/contentline"
	"harbour/internal/props"
	"harbour/internal/visibility"
)

// The Care calendar's window around today, in days.
const (
	ProjectionBack  = 14
	ProjectionAhead = 120
)

const careProdID = "-//Harbour//Care 1//EN"

// Projection returns the computed provider of the Care calendar.
func (s *Service) Projection() calstore.Computed { return &projection{s: s} }

type projection struct{ s *Service }

// viewer loads the person the calendar is read for; nil (and no error) means somebody who sees nothing.
func (p *projection) viewer(userID string) *core.Record {
	rec, err := p.s.app.FindRecordById("users", userID)
	if err != nil {
		return nil
	}
	return rec
}

func (p *projection) window() (from, to model.Date, err error) {
	today, err := p.s.today()
	if err != nil {
		return "", "", err
	}
	return today.AddDays(-ProjectionBack), today.AddDays(ProjectionAhead), nil
}

// Version is the sync token of the collection: the cheap stamp of care's inputs, today's date and the viewer's role,
// so a poll costs a few indexed reads and the projection runs only when the token moved (stamp.go).
func (p *projection) Version(ctx context.Context, userID string, _ *calstore.Collection) (string, error) {
	today, err := p.s.today()
	if err != nil {
		return "", err
	}
	role := ""
	if rec := p.viewer(userID); rec != nil {
		role = rec.GetString("role") + ":" + rec.Id
	}
	return p.s.stampOf(ctx, nil, "care-calendar|"+string(today)+"|"+role, "", "")
}

// List returns the objects the viewer may see. The list is built when the version moved and kept per viewer until it moves
// again, so a phone's multiget, query and sync after one another cost one build; the version is read before the build, so
// a write in between leaves the kept list older than its version, never newer.
func (p *projection) List(ctx context.Context, userID string, c *calstore.Collection) ([]calstore.ComputedObject, error) {
	ver, err := p.Version(ctx, userID, c)
	if err != nil {
		return nil, err
	}
	p.s.listMu.Lock()
	if kept, ok := p.s.lists[userID]; ok && kept.version == ver {
		p.s.listMu.Unlock()
		return kept.objects, nil
	}
	p.s.listMu.Unlock()
	out, err := p.build(ctx, userID)
	if err != nil {
		return nil, err
	}
	p.s.listMu.Lock()
	if p.s.lists == nil {
		p.s.lists = map[string]keptList{}
	}
	p.s.lists[userID] = keptList{version: ver, objects: out}
	p.s.listMu.Unlock()
	return out, nil
}

// keptList is a viewer's built list with the version it was built for.
type keptList struct {
	version string
	objects []calstore.ComputedObject
}

// build computes the list from the inputs.
func (p *projection) build(ctx context.Context, userID string) ([]calstore.ComputedObject, error) {
	rec := p.viewer(userID)
	if rec == nil {
		return nil, nil
	}
	from, to, err := p.window()
	if err != nil {
		return nil, err
	}
	in, err := p.s.LoadInputs(ctx, nil, from, to)
	if err != nil {
		return nil, err
	}
	zone, err := time.LoadLocation(in.Zone)
	if err != nil {
		zone = time.UTC
	}
	b := &builder{in: in, zone: zone, short: map[string]string{}, places: map[string]string{}}
	for _, pe := range in.People {
		b.short[pe.ID] = pe.Short
	}
	for _, pl := range in.Places {
		b.places[pl.ID] = pl.Name
	}
	v := visibility.ViewerOf(rec)
	var out []calstore.ComputedObject
	seen := map[string]bool{}
	for monday := from.Monday(); monday <= to; monday = monday.AddDays(7) {
		wk := visibility.RedactCareWeek(v, engine.Week(in, monday))
		for _, day := range wk.Days {
			if day.Date < from || day.Date > to {
				continue
			}
			for _, bl := range day.Blocks {
				if o, ok := b.block(day.Date, bl); ok && !seen[o.Href] {
					seen[o.Href] = true
					out = append(out, o)
				}
			}
		}
	}
	return out, nil
}

type builder struct {
	in     *engine.Inputs
	zone   *time.Location
	short  map[string]string
	places map[string]string
}

func (b *builder) names(ids []string) string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if n := b.short[id]; n != "" {
			out = append(out, n)
		}
	}
	return andList(out)
}

func compact(t model.Time) string { return strings.ReplaceAll(string(t), ":", "") }

// blockSummary is "Nina · School", "Pip · Oma at ours", "Pip · Home with Jelle"; a label wins.
func (b *builder) blockSummary(bl model.Block) string {
	child := b.short[bl.Child]
	if bl.Label != "" {
		return child + " · " + bl.Label
	}
	k, ok := kinds.Lookup(bl.Kind)
	if !ok {
		return child
	}
	switch {
	case k.ID == kinds.KindHome:
		if len(bl.People) > 0 {
			return child + " · Home with " + b.names(bl.People)
		}
		return child + " · " + k.Label
	case !k.PlaceKind:
		first := ""
		if len(bl.People) > 0 {
			first = b.short[bl.People[0]]
		}
		label := strings.NewReplacer("{helpers}", b.names(bl.People), "{helper}", first, "{person}", first).Replace(k.Label)
		return child + " · " + label
	}
	return child + " · " + k.Label
}

func (b *builder) stampOf(d model.Date) string {
	return strings.ReplaceAll(string(d), "-", "") + "T000000Z"
}

func (b *builder) event(uid string, d model.Date, summary, location, forWho, valueKey, value string) *contentline.Component {
	ev := contentline.NewComponent("VEVENT")
	ev.Add(contentline.NewTextLine("UID", uid))
	ev.Add(contentline.NewLine("DTSTAMP", b.stampOf(d)))
	ev.Add(contentline.NewTextLine("SUMMARY", summary))
	if location != "" {
		ev.Add(contentline.NewTextLine("LOCATION", location))
	}
	ev.Add(contentline.NewLine("TRANSP", "TRANSPARENT"))
	ev.Add(contentline.NewTextLine("CATEGORIES", "Care"))
	ev.Add(contentline.NewTextLine(props.PropFor, forWho))
	ev.Add(contentline.NewLine(valueKey, value))
	return ev
}

func (b *builder) wrap(ev *contentline.Component, href, uid string) (calstore.ComputedObject, bool) {
	root := contentline.NewComponent("VCALENDAR")
	root.Add(contentline.NewLine("VERSION", "2.0"))
	root.Add(contentline.NewLine("PRODID", careProdID))
	root.AddChild(ev)
	if root.Check() != nil {
		return calstore.ComputedObject{}, false
	}
	ix, err := ical.ReadIndex(root, b.zone)
	if err != nil {
		return calstore.ComputedObject{}, false
	}
	data := root.Bytes()
	return calstore.ComputedObject{Href: href, UID: uid, ETag: calstore.ETagOf(data), Data: data, Index: ix}, true
}

func (b *builder) local(d model.Date, t model.Time) string {
	return strings.ReplaceAll(string(d), "-", "") + "T" + compact(t) + "00"
}

func (b *builder) block(d model.Date, bl model.Block) (calstore.ComputedObject, bool) {
	k, ok := kinds.Lookup(bl.Kind)
	if !ok || !validTime(bl.From) || !validTime(bl.To) {
		return calstore.ComputedObject{}, false
	}
	uid := fmt.Sprintf("urn:harbour:care:block:%s:%s:%s", d, bl.Child, compact(bl.From))
	loc := bl.Where
	if loc == "" {
		loc = b.places[bl.Place]
	}
	ev := b.event(uid, d, b.blockSummary(bl), loc, bl.Child, props.PropCareKind, k.Ical)
	ds, de := contentline.NewLine("DTSTART", b.local(d, bl.From)), contentline.NewLine("DTEND", b.local(d, bl.To))
	ds.SetParam("TZID", b.zone.String())
	de.SetParam("TZID", b.zone.String())
	ev.Add(ds)
	ev.Add(de)
	return b.wrap(ev, fmt.Sprintf("care-%s-%s-%s.ics", d, bl.Child, compact(bl.From)), uid)
}
