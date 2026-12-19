// @file projection_test.go
// @description Tests of the Care calendar's projection: golden VEVENTs for the seed's Wednesday (blocks only: handoffs are Family calendar events), the window, per-viewer redaction, stable ETags, and a version that changes with a rule and with the day.
package care_test

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/care"
)

var dateInHref = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}`)

func listCare(t *testing.T, w *world, who string) map[string]calstore.ComputedObject {
	t.Helper()
	objs, err := w.svc.Projection().List(context.Background(), w.ids[who], nil)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]calstore.ComputedObject{}
	for _, o := range objs {
		m[o.Href] = o
	}
	return m
}

// named replaces ids in a text by the names of the people, so goldens do not hold random ids.
func named(w *world, s string) string {
	for name, id := range w.ids {
		s = strings.ReplaceAll(s, id, "@"+name)
	}
	return strings.ReplaceAll(s, "\r\n", "\n")
}

func TestProjectionGoldenWednesday(t *testing.T) {
	w := newWorld(t)
	objs := listCare(t, w, "jelle")
	const wrap = "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:-//Harbour//Care 1//EN\nBEGIN:VEVENT\n%s\nEND:VEVENT\nEND:VCALENDAR\n"
	golden := map[string]string{
		"care-2026-11-11-@pip-0800.ics": "UID:urn:harbour:care:block:2026-11-11:@pip:0800\nDTSTAMP:20261111T000000Z\nSUMMARY:Pip · Daycare\nLOCATION:De Berkhof\nTRANSP:TRANSPARENT\nCATEGORIES:Care\nX-HARBOUR-FOR:@pip\nX-HARBOUR-CARE-KIND:DAY\nDTSTART;TZID=Europe/Amsterdam:20261111T080000\nDTEND;TZID=Europe/Amsterdam:20261111T180000",
		"care-2026-11-11-@tim-0830.ics": "UID:urn:harbour:care:block:2026-11-11:@tim:0830\nDTSTAMP:20261111T000000Z\nSUMMARY:Tim · School\nLOCATION:De Rozenhoek\nTRANSP:TRANSPARENT\nCATEGORIES:Care\nX-HARBOUR-FOR:@tim\nX-HARBOUR-CARE-KIND:SCHOOL\nDTSTART;TZID=Europe/Amsterdam:20261111T083000\nDTEND;TZID=Europe/Amsterdam:20261111T123000",
	}
	byName := map[string]calstore.ComputedObject{}
	for href, o := range objs {
		byName[named(w, href)] = o
		// Drop-offs and pick-ups are events on the Family calendar now, not part of the Care calendar.
		if strings.HasPrefix(href, "handoff-") {
			t.Errorf("the Care calendar still has a handoff: %s", href)
		}
	}
	for href, body := range golden {
		o, ok := byName[href]
		if !ok {
			t.Errorf("%s is missing", href)
			continue
		}
		want := strings.Replace(wrap, "%s", body, 1)
		if got := named(w, string(o.Data)); got != want {
			t.Errorf("%s\n got:\n%s\nwant:\n%s", href, got, want)
		}
		if o.ETag == "" || o.UID == "" || o.Index.RangeStart.IsZero() {
			t.Errorf("%s: etag/uid/index missing: %+v", href, o)
		}
	}
}

func TestProjectionWindow(t *testing.T) {
	w := newWorld(t) // today is Monday 9 November
	objs := listCare(t, w, "jelle")
	min, max := "9999", ""
	for href := range objs {
		d := dateInHref.FindString(href)
		if d < min {
			min = d
		}
		if d > max {
			max = d
		}
	}
	if min < "2026-10-26" || max > "2027-03-09" || max < "2027-03-01" {
		t.Errorf("window = %s .. %s, want within 26 Oct 2026 .. 9 Mar 2027", min, max)
	}
	if min > "2026-10-30" {
		t.Errorf("window starts %s: 14 days back from 9 Nov holds weekdays from 26 Oct", min)
	}
}

func TestProjectionPerViewer(t *testing.T) {
	w := newWorld(t)
	nina := listCare(t, w, "nina")
	if len(nina) == 0 {
		t.Fatal("Nina sees nothing")
	}
	for href, o := range nina {
		text := string(o.Data)
		if strings.Contains(text, w.ids["pip"]) || strings.Contains(text, w.ids["tim"]) || strings.Contains(text, "Pip ·") || strings.Contains(text, "Tim ·") {
			t.Fatalf("Nina is given %s:\n%s", href, text)
		}
	}
	if got, err := w.svc.Projection().List(context.Background(), "nobody", nil); err != nil || len(got) != 0 {
		t.Errorf("an unknown viewer: %d objects, %v", len(got), err)
	}
}

func TestProjectionVersionAndETags(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	p := w.svc.Projection()
	v1, err := p.Version(ctx, w.ids["jelle"], nil)
	if err != nil {
		t.Fatal(err)
	}
	if v2, _ := p.Version(ctx, w.ids["jelle"], nil); v1 != v2 {
		t.Errorf("an unchanged input changed the version: %s %s", v1, v2)
	}
	before := listCare(t, w, "jelle")

	// A change to a rule changes the version and only the ETags it touches.
	rule := w.rule("pip", 3, "day")
	w.expect(200, "jelle", "PATCH", "/api/care/rules/"+rule, `{"to":"17:30"}`, nil)
	v3, _ := p.Version(ctx, w.ids["jelle"], nil)
	if v3 == v1 {
		t.Error("a changed rule left the version as it was")
	}
	after := listCare(t, w, "jelle")
	same, changed := 0, 0
	for href, o := range after {
		if b, ok := before[href]; ok && b.ETag == o.ETag {
			same++
		} else {
			changed++
		}
	}
	if same == 0 || changed == 0 || changed > len(after)/2 {
		t.Errorf("etags: %d same, %d changed", same, changed)
	}

	// The day rolling over changes the token though nothing was edited.
	w.now = w.now.Add(24 * time.Hour)
	v4, _ := p.Version(ctx, w.ids["jelle"], nil)
	if v4 == v3 {
		t.Error("the version did not change when the day rolled")
	}
	if v5, _ := p.Version(ctx, w.ids["nina"], nil); v5 == v4 {
		t.Error("two viewers share a version")
	}
	_ = care.ProjectionAhead
}
