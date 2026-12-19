// @file h3_test.go
// @description The seed week: /range answers the seed's blocks, the status line counts 24 events, 7 legs with 6 covered and 6 of 7 dinners; a golden pins the summaries, times and lanes.
package calendar_test

import (
	"encoding/json"
	"flag"
	"os"
	"sort"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func TestH3WeekRange(t *testing.T) {
	w := newWorld(t)
	r := w.h3("jelle")
	if r.TZ != "Europe/Amsterdam" {
		t.Errorf("tz = %s", r.TZ)
	}
	if r.Status.Events != 24 || r.Status.Dinners.Days != 7 || r.Status.Dinners.Planned != 6 {
		t.Errorf("status = %+v, want 24 events, 7 days 6 planned", r.Status)
	}
	// The seed's 24 events; the care plan's drop-offs and pick-ups are events too, kept out of the golden:
	// 25, with siblings who share one ("Drop off Nina and Tim") as one event.
	events, handoffs := 0, 0
	for _, in := range r.Instances {
		if in.Handoff != "" {
			handoffs++
		} else {
			events++
		}
	}
	if events != 24 || handoffs != 25 {
		t.Errorf("%d events and %d drop-offs and pick-ups, want 24 and 25", events, handoffs)
	}
	if len(r.Meals) != 6 {
		t.Errorf("%d meals", len(r.Meals))
	}
	if len(r.Birthdays) != 1 || r.Birthdays[0].ShortName != "Opa" || r.Birthdays[0].Date != "2026-11-15" || r.Birthdays[0].Turns == nil || *r.Birthdays[0].Turns != 74 {
		t.Errorf("birthdays = %+v", r.Birthdays)
	}

	type line struct {
		Summary, Start, End string
		AllDay              bool `json:",omitempty"`
		Lanes               []string
		Hue                 string
	}
	var got []line
	for _, in := range r.Instances {
		if in.Handoff != "" {
			continue
		}
		var lanes []string
		for _, id := range in.Lanes {
			lanes = append(lanes, w.names[id])
		}
		sort.Strings(lanes)
		got = append(got, line{in.Summary, in.Start, in.End, in.AllDay, lanes, in.Hue})
	}
	b, _ := json.MarshalIndent(got, "", "  ")
	path := "testdata/h3-week.golden.json"
	if *update {
		if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update)", err)
	}
	if strings.TrimSpace(string(want)) != strings.TrimSpace(string(b)) {
		t.Errorf("the seed week differs from %s (run with -update and look at the diff):\n%s", path, b)
	}
}

func TestRangeETagAnd304(t *testing.T) {
	w := newWorld(t)
	url := "/api/calendar/range?from=2026-11-09&to=2026-11-16"
	code, _, h := w.do("jelle", "GET", url, "")
	etag := h.Get("ETag")
	if code != 200 || !strings.HasPrefix(etag, `"`) {
		t.Fatalf("%d %q", code, etag)
	}
	if code, _, _ := w.do("jelle", "GET", url, "", "If-None-Match", etag); code != 304 {
		t.Errorf("If-None-Match %s gave %d", etag, code)
	}
	if code, _, _ := w.do("jelle", "GET", url, "", "If-None-Match", `"other"`); code != 200 {
		t.Errorf("a different ETag gave %d", code)
	}
}

func TestRangeErrors(t *testing.T) {
	w := newWorld(t)
	for url, want := range map[string]int{
		"/api/calendar/range":                                                   400,
		"/api/calendar/range?from=2026-11-09":                                   400,
		"/api/calendar/range?from=2026-11-09&to=2026-01-01":                     400,
		"/api/calendar/range?from=2026-01-01&to=2026-06-01":                     400, // over 62 days
		"/api/calendar/range?from=2026-11-09&to=2026-11-16&tz=Nowhere/X":        400,
		"/api/calendar/range?from=2026-11-09&to=2026-11-16&tz=America/New_York": 200,
	} {
		if code, _, _ := w.do("jelle", "GET", url, ""); code != want {
			t.Errorf("%s = %d, want %d", url, code, want)
		}
	}
	if code, _, _ := w.do("anonymous", "GET", "/api/calendar/range?from=2026-11-09&to=2026-11-16", ""); code != 401 {
		t.Errorf("anonymous = %d", code)
	}
}
