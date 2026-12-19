// @file query_cal.go
// @description REPORT calendar-query (with C:expand) and calendar-multiget.
// Used by: report.go.
//
// The index prefilters by time range (`calstore.Window`, an upper bound that includes every recurring object whose span
// reaches the range), then `recur` and the filters run on the tree the viewer sees. `calendar-data` returns the whole
// object; partial `comp` and `prop` selections and `limit-recurrence-set` are read as "the whole object". `C:expand`
// returns the instances in the range as separate VEVENTs, in UTC for timed events and as dates for all-day ones.
package dav

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/dav/davxml"
	"harbour/internal/recur"
)

var cExpand = davxml.C("expand")

// calendarQuery answers a C:calendar-query.
func (q *rq) calendarQuery(cv *collView, body *davxml.Elem) {
	req := propRequest{}
	if p := body.Child(davxml.D("prop")); p != nil {
		req = parsePropList(p)
	}
	var filter *compFilter
	if f := body.Child(davxml.C("filter")); f != nil {
		top := f.Child(davxml.C("comp-filter"))
		if top == nil {
			q.fail(http.StatusBadRequest, "the filter needs a comp-filter")
			return
		}
		cf, ok := parseCompFilter(top)
		if !ok {
			q.fail(http.StatusBadRequest, "malformed filter")
			return
		}
		filter = &cf
	}
	display := q.householdZone()
	mc := &matchCtx{display: display, closedDay: q.s.closedDayFor(q.ctx)}
	expand, err := q.expandFunc(req, display, mc)
	if err != nil {
		q.fail(http.StatusBadRequest, err.Error())
		return
	}

	// Candidates: the time range of a VEVENT comp-filter narrows them through the index.
	var from, to time.Time
	ranged := false
	if filter != nil {
		for _, sub := range filter.comps {
			if sub.name == "VEVENT" && sub.tr != nil {
				from, to = sub.tr.bounds()
				ranged = true
			}
		}
	}
	t := q.t
	var rs []davxml.Response
	add := func(ov objView) {
		rs = append(rs, q.objProps(cv, ov, expand).respond(objHref(t.Home, t.User, t.Seg, ov.Name), req))
	}

	if cv.Collection.Source == "computed" {
		objs, err := q.computedObjects(cv)
		if err != nil {
			q.fail(http.StatusInternalServerError, fmt.Sprintf("list computed: %v", err))
			return
		}
		for _, ov := range objs {
			root, err := contentline.Parse(ov.Data)
			if err != nil {
				continue
			}
			if filter == nil || filter.matchRoot(mc, root) {
				add(ov)
			}
		}
		q.multistatus(rs, "")
		return
	}

	var objs []calstore.Object
	if ranged {
		objs, err = q.s.store.Window(q.ctx, []string{cv.Collection.ID}, from, to)
	} else {
		objs, err = q.s.store.List(q.ctx, cv.Collection.ID, true)
	}
	if err != nil {
		q.fail(http.StatusInternalServerError, fmt.Sprintf("query: %v", err))
		return
	}
	sort.Slice(objs, func(i, j int) bool { return objs[i].Href < objs[j].Href })
	for i := range objs {
		o := &objs[i]
		root, _, ok := q.visibleTree(cv, o)
		if !ok {
			continue
		}
		if filter != nil && !filter.matchRoot(mc, root) {
			continue
		}
		if ov, ok := q.present(cv, o, "", true); ok {
			add(ov)
		}
	}
	q.multistatus(rs, "")
}

// expandFunc returns the function that renders calendar-data for the request: nil when it carries no C:expand.
func (q *rq) expandFunc(req propRequest, display *time.Location, mc *matchCtx) (func(objView, *davxml.Elem) (string, error), error) {
	cd := req.find(cCalData)
	if cd == nil || cd.Child(cExpand) == nil {
		return nil, nil
	}
	ex := cd.Child(cExpand)
	tr, ok := parseTimeRange(ex)
	if !ok || !tr.hasStart || !tr.hasEnd {
		return nil, fmt.Errorf("C:expand needs a start and an end")
	}
	return func(ov objView, _ *davxml.Elem) (string, error) {
		root, err := contentline.Parse(ov.Data)
		if err != nil {
			return "", err
		}
		return expandObject(root, tr.start, tr.end, display, mc.closedDay)
	}, nil
}

// expandObject renders the instances of an event in the range as one VCALENDAR of separate VEVENTs.
func expandObject(root *contentline.Component, from, to time.Time, display *time.Location, closed func(recur.Date) bool) (string, error) {
	insts, err := recur.Expand(root, recur.Options{From: from, To: to, Display: display, ClosedDay: closed, MaxInstances: maxExpand})
	if err != nil {
		return "", err
	}
	out := contentline.NewComponent("VCALENDAR")
	out.Add(contentline.NewLine("VERSION", "2.0"))
	prod := "-//Harbour//DAV//EN"
	if p := root.Get("PRODID"); p != nil {
		prod = p.Value
	}
	out.Add(contentline.NewLine("PRODID", prod))
	for _, in := range insts {
		out.AddChild(instanceEvent(in, display))
	}
	return string(out.Bytes()), nil
}

const (
	utcLayout  = "20060102T150405Z"
	dateLayout = "20060102"
)

// instanceEvent copies the component of an instance with its own start, end and RECURRENCE-ID, and no recurrence data.
func instanceEvent(in recur.Instance, display *time.Location) *contentline.Component {
	ev := in.Component.Clone()
	ev.Remove(func(l *contentline.Line) bool {
		switch l.Name {
		case "RRULE", "RDATE", "EXDATE", "EXRULE", "RECURRENCE-ID", "DTSTART", "DTEND", "DURATION":
			return true
		}
		return false
	})
	recurring := !in.RecurrenceID.IsZero()
	if in.DateOnly {
		start, end := in.Start.In(display), in.End.In(display)
		ev.Add(dateLine("DTSTART", start))
		ev.Add(dateLine("DTEND", end))
		if recurring {
			ev.Add(dateLine("RECURRENCE-ID", in.RecurrenceID.In(display)))
		}
	} else {
		ev.Add(contentline.NewLine("DTSTART", in.Start.UTC().Format(utcLayout)))
		ev.Add(contentline.NewLine("DTEND", in.End.UTC().Format(utcLayout)))
		if recurring {
			ev.Add(contentline.NewLine("RECURRENCE-ID", in.RecurrenceID.UTC().Format(utcLayout)))
		}
	}
	return ev
}

func dateLine(name string, t time.Time) *contentline.Line {
	l := contentline.NewLine(name, t.Format(dateLayout))
	l.SetParam("VALUE", "DATE")
	return l
}

// calendarMultiget answers a C:calendar-multiget; addressbook-multiget shares the code.
func (q *rq) multiget(cv *collView, body *davxml.Elem) {
	req := propRequest{}
	if p := body.Child(davxml.D("prop")); p != nil {
		req = parsePropList(p)
	}
	hrefs := body.Children(davxml.D("href"))
	if len(hrefs) > maxMultigetHref {
		q.precondition(http.StatusForbidden, davxml.El(davxml.D("number-of-matches-within-limits")))
		return
	}
	display := q.householdZone()
	mc := &matchCtx{display: display, closedDay: q.s.closedDayFor(q.ctx)}
	var expand func(objView, *davxml.Elem) (string, error)
	if !cv.isCard() {
		var err error
		if expand, err = q.expandFunc(req, display, mc); err != nil {
			q.fail(http.StatusBadRequest, err.Error())
			return
		}
	}
	t := q.t
	base := collHref(t.Home, t.User, t.Seg)
	ver, needData := req.cardVersion(), req.wantsData()
	var rs []davxml.Response
	for _, h := range hrefs {
		given := h.Content()
		name, ok := nameUnder(given, base)
		if !ok {
			rs = append(rs, davxml.Response{Href: given, Status: http.StatusNotFound})
			continue
		}
		ov, found, err := q.objectOf(cv, name, ver, needData)
		if err != nil {
			q.fail(http.StatusInternalServerError, fmt.Sprintf("multiget: %v", err))
			return
		}
		if !found {
			rs = append(rs, davxml.Response{Href: given, Status: http.StatusNotFound})
			continue
		}
		rs = append(rs, q.objProps(cv, ov, expand).respond(objHref(t.Home, t.User, t.Seg, ov.Name), req))
	}
	q.multistatus(rs, "")
}

// nameUnder extracts the object name from an href (a path or an absolute URL) that lies directly inside the collection.
func nameUnder(href, base string) (string, bool) {
	p := href
	if i := strings.Index(p, "://"); i >= 0 {
		rest := p[i+3:]
		j := strings.Index(rest, "/")
		if j < 0 {
			return "", false
		}
		p = rest[j:]
	}
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	rest, ok := strings.CutPrefix(p, base)
	if !ok || rest == "" || strings.Contains(rest, "/") {
		return "", false
	}
	name, err := unescapeSegment(rest)
	if err != nil || !validName(name) {
		return "", false
	}
	return name, true
}
