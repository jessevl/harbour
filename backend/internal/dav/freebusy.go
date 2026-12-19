// @file freebusy.go
// @description REPORT free-busy-query: a VFREEBUSY for a range, from the events the viewer sees at Busy or above.
// Used by: report.go.
//
// Transparent and cancelled instances are left out, tentative ones are BUSY-TENTATIVE, and the periods are merged and
// clipped to the range. The events are read through the same redaction as every other exit, so the answer never shows
// more than the calendar does.
package dav

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/dav/davxml"
	"harbour/internal/recur"
)

type period struct{ start, end time.Time }

func mergePeriods(ps []period) []period {
	sort.Slice(ps, func(i, j int) bool { return ps[i].start.Before(ps[j].start) })
	var out []period
	for _, p := range ps {
		if n := len(out); n > 0 && !p.start.After(out[n-1].end) {
			if p.end.After(out[n-1].end) {
				out[n-1].end = p.end
			}
			continue
		}
		out = append(out, p)
	}
	return out
}

func (q *rq) freeBusy(cv *collView, body *davxml.Elem) {
	tre := body.Child(davxml.C("time-range"))
	if tre == nil {
		q.fail(http.StatusBadRequest, "free-busy-query needs a time-range")
		return
	}
	tr, ok := parseTimeRange(tre)
	if !ok || !tr.hasStart || !tr.hasEnd || !tr.end.After(tr.start) {
		q.fail(http.StatusBadRequest, "the time-range needs a start before its end")
		return
	}
	display := q.householdZone()
	closed := q.s.closedDayFor(q.ctx)

	var trees []*contentline.Component
	if cv.Collection.Source == "computed" {
		objs, err := q.computedObjects(cv)
		if err != nil {
			q.fail(http.StatusInternalServerError, fmt.Sprintf("free-busy: %v", err))
			return
		}
		for _, ov := range objs {
			if root, err := contentline.Parse(ov.Data); err == nil {
				trees = append(trees, root)
			}
		}
	} else {
		objs, err := q.s.store.Window(q.ctx, []string{cv.Collection.ID}, tr.start, tr.end)
		if err != nil {
			q.fail(http.StatusInternalServerError, fmt.Sprintf("free-busy: %v", err))
			return
		}
		for i := range objs {
			if root, lvl, ok := q.visibleTree(cv, &objs[i]); ok && lvl >= Busy {
				trees = append(trees, root)
			}
		}
	}

	var busy, tentative []period
	for _, root := range trees {
		insts, err := recur.Expand(root, recur.Options{From: tr.start, To: tr.end, Display: display, ClosedDay: closed, MaxInstances: maxExpand})
		if err != nil {
			continue
		}
		for _, in := range insts {
			c := in.Component
			// An all-day event is free unless it says OPAQUE; a timed one is busy unless it says TRANSPARENT.
			transp := ""
			if l := c.Get("TRANSP"); l != nil {
				transp = strings.ToUpper(strings.TrimSpace(l.Value))
			}
			if transp == "TRANSPARENT" || (in.DateOnly && transp != "OPAQUE") {
				continue
			}
			status := ""
			if l := c.Get("STATUS"); l != nil {
				status = strings.ToUpper(strings.TrimSpace(l.Value))
			}
			if status == "CANCELLED" || in.Cancelled {
				continue
			}
			p := period{start: maxTime(in.Start, tr.start), end: minTime(in.End, tr.end)}
			if !p.end.After(p.start) {
				continue
			}
			if status == "TENTATIVE" {
				tentative = append(tentative, p)
			} else {
				busy = append(busy, p)
			}
		}
	}

	var b strings.Builder
	line := func(s string) { b.WriteString(s + "\r\n") }
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//Harbour//DAV//EN")
	line("BEGIN:VFREEBUSY")
	line("DTSTAMP:" + time.Now().UTC().Format(utcLayout))
	line("DTSTART:" + tr.start.UTC().Format(utcLayout))
	line("DTEND:" + tr.end.UTC().Format(utcLayout))
	for _, set := range []struct {
		typ string
		ps  []period
	}{{"BUSY", mergePeriods(busy)}, {"BUSY-TENTATIVE", mergePeriods(tentative)}} {
		if len(set.ps) == 0 {
			continue
		}
		parts := make([]string, len(set.ps))
		for i, p := range set.ps {
			parts[i] = p.start.UTC().Format(utcLayout) + "/" + p.end.UTC().Format(utcLayout)
		}
		line("FREEBUSY;FBTYPE=" + set.typ + ":" + strings.Join(parts, ","))
	}
	line("END:VFREEBUSY")
	line("END:VCALENDAR")

	h := q.w.Header()
	h.Set("Content-Type", "text/calendar; charset=utf-8")
	h.Set("Content-Length", fmt.Sprint(b.Len()))
	q.w.WriteHeader(http.StatusOK)
	_, _ = q.w.Write([]byte(b.String()))
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
