// @file handoffs_test.go
// @description Handler tests of handoffs: marks (I'll do it, a new time, "Who?"), stored handoffs for events, and the check-in with its undo, for adults and for a helper who may check in only her own legs.
package care_test

import (
	"testing"
	"time"
)

type handoffView struct {
	Legs     []string
	Time     string
	Kind     string
	State    string
	DoneAt   *string
	DoneBy   *string
	By       *string
	Children []string
}

type dayView struct {
	Date     string
	Handoffs []handoffView
}

// legsAt finds the legs of the handoff at a time and kind on a date.
func legsAt(t *testing.T, w *world, date, at, kind string) []string {
	t.Helper()
	var day dayView
	w.expect(200, "jelle", "GET", "/api/care/day?date="+date, "", &day)
	for _, h := range day.Handoffs {
		if h.Time == at && h.Kind == kind {
			return h.Legs
		}
	}
	t.Fatalf("no %s at %s on %s: %+v", kind, at, date, day.Handoffs)
	return nil
}

func TestMarksSetWhoAndTime(t *testing.T) {
	w := newWorld(t)
	legs := legsAt(t, w, "2026-11-11", "16:45", "pick")
	var day dayView
	w.expect(200, "jelle", "PATCH", "/api/care/handoffs", jsonBody(t, obj{"legs": legs, "by": w.ids["jelle"]}), &day)
	for _, h := range day.Handoffs {
		if h.Time == "16:45" && (h.By == nil || *h.By != w.ids["jelle"] || h.State != "set") {
			t.Errorf("after I'll do it: %+v", h)
		}
	}
	var wk weekJSON
	w.expect(200, "jelle", "GET", "/api/care/week?from=2026-11-09", "", &wk)
	if len(wk.Status.OpenHandoffs) != 0 {
		t.Errorf("open handoffs after setting it: %+v", wk.Status.OpenHandoffs)
	}

	// A new time, then back to "Who?" (null).
	w.expect(200, "mila", "PATCH", "/api/care/handoffs", jsonBody(t, obj{"legs": legs, "time": "17:00"}), nil)
	w.expect(200, "mila", "PATCH", "/api/care/handoffs", jsonBody(t, obj{"legs": legs, "by": nil}), &day)
	found := false
	for _, h := range day.Handoffs {
		if h.Time == "17:00" && h.By == nil && h.State == "open" {
			found = true
		}
	}
	if !found {
		t.Errorf("Who? at 17:00 not found: %+v", day.Handoffs)
	}
	// The day's person and time are on the calendar's occurrence now: no mark is left to hold them.
	if n, _ := w.srv.App.CountRecords("handoff_marks"); n != 0 {
		t.Errorf("%d marks left for one leg", n)
	}

	for name, bad := range map[string]obj{
		"no legs":  {"by": w.ids["jelle"]},
		"bad leg":  {"legs": []string{"nonsense"}, "by": w.ids["jelle"]},
		"nothing":  {"legs": legs},
		"a kid":    {"legs": legs, "by": w.ids["nina"]},
		"bad time": {"legs": legs, "time": "five"},
	} {
		var e struct {
			Data struct{ Fields map[string]string }
		}
		w.expect(400, "jelle", "PATCH", "/api/care/handoffs", jsonBody(t, bad), &e)
		if len(e.Data.Fields) == 0 {
			t.Errorf("%s: no field error", name)
		}
	}
	w.expect(403, "nina", "PATCH", "/api/care/handoffs", `{}`, nil)
	w.expect(401, "", "PATCH", "/api/care/handoffs", `{}`, nil)
}

func TestStoredHandoffsForEvents(t *testing.T) {
	w := newWorld(t)
	tim := w.ids["tim"]
	var h struct{ ID, Event string }
	w.expect(201, "jelle", "POST", "/api/care/handoffs", jsonBody(t, obj{"weekday": 5, "start": "2026-11-13", "end": "2026-12-04", "time": "16:00", "kind": "pick", "children": []string{tim}, "by": w.ids["mila"], "event": "uid-1@x"}), &h)
	if h.ID == "" || h.Event != "uid-1@x" {
		t.Fatalf("stored = %+v", h)
	}
	var day dayView
	w.expect(200, "jelle", "GET", "/api/care/day?date=2026-11-20", "", &day)
	has := func(at string) bool {
		for _, x := range day.Handoffs {
			if x.Time == at && x.Kind == "pick" && x.By != nil && *x.By == w.ids["mila"] {
				return true
			}
		}
		return false
	}
	if !has("16:00") {
		t.Errorf("the weekly pick-up is not on 20 November: %+v", day.Handoffs)
	}
	w.expect(200, "jelle", "GET", "/api/care/day?date=2026-12-11", "", &day)
	if has("16:00") {
		t.Error("the weekly pick-up ran past its end")
	}
	w.expect(204, "jelle", "DELETE", "/api/care/handoffs/"+h.ID, "", nil)
	w.expect(404, "jelle", "DELETE", "/api/care/handoffs/"+h.ID, "", nil)

	good := obj{"date": "2026-11-12", "time": "17:00", "kind": "pick", "children": []string{tim}}
	for name, change := range map[string]obj{
		"both":     {"weekday": 3},
		"neither":  {"date": nil},
		"time":     {"time": "late"},
		"kind":     {"kind": "carry"},
		"children": {"children": []string{}},
		"a helper": {"children": []string{w.ids["oma"]}},
		"by":       {"by": w.ids["tim"]},
		"weekday":  {"date": nil, "weekday": 9, "start": "2026-11-11"},
	} {
		body := obj{}
		for k, v := range good {
			body[k] = v
		}
		for k, v := range change {
			if v == nil {
				delete(body, k)
			} else {
				body[k] = v
			}
		}
		w.expect(400, "jelle", "POST", "/api/care/handoffs", jsonBody(t, body), nil)
		_ = name
	}
	w.expect(403, "nina", "POST", "/api/care/handoffs", jsonBody(t, good), nil)
	w.expect(403, "nina", "DELETE", "/api/care/handoffs/"+h.ID, "", nil)
}

func TestCheckInAndUndo(t *testing.T) {
	w := newWorld(t)

	drop := legsAt(t, w, "2026-11-11", "08:15", "drop")
	var day dayView
	w.expect(200, "jelle", "POST", "/api/care/handoffs/done", jsonBody(t, obj{"legs": drop}), &day)
	for _, h := range day.Handoffs {
		if h.Time == "08:15" && (h.State != "done" || h.DoneAt == nil || *h.DoneAt != "07:42" || h.DoneBy == nil || *h.DoneBy != w.ids["jelle"]) {
			t.Errorf("after the check-in: %+v", h)
		}
	}
	// Mila hears of it, Jelle does not.
	told := map[string]string{}
	for _, s := range w.notifier.Sent() {
		told[s.User] = s.N.Body
	}
	if told[w.ids["mila"]] != "Jelle dropped off Pip, 07:42" || told[w.ids["jelle"]] != "" {
		t.Errorf("notifications = %+v", told)
	}
	w.expect(204, "mila", "DELETE", "/api/care/handoffs/done", jsonBody(t, obj{"legs": drop}), nil)
	w.expect(200, "jelle", "GET", "/api/care/day?date=2026-11-11", "", &day)
	for _, h := range day.Handoffs {
		if h.Time == "08:15" && h.State == "done" {
			t.Error("the check-in survived its undo")
		}
	}
}

func TestACheckInTakesTheTimeItHappened(t *testing.T) {
	w := newWorld(t)
	drop := legsAt(t, w, "2026-11-11", "08:15", "drop")
	at := func(d time.Duration) string { return w.now.Add(d).UTC().Format(time.RFC3339) }

	for name, when := range map[string]string{"future": at(10 * time.Minute), "old": at(-13 * time.Hour), "garbled": "yesterday"} {
		w.expect(400, "jelle", "POST", "/api/care/handoffs/done", jsonBody(t, obj{"legs": drop, "at": when}), nil)
		_ = name
	}
	var day dayView
	w.expect(200, "jelle", "POST", "/api/care/handoffs/done", jsonBody(t, obj{"legs": drop, "at": at(-45 * time.Minute)}), &day)
	for _, h := range day.Handoffs {
		if h.Time == "08:15" && (h.DoneAt == nil || *h.DoneAt != "06:57") {
			t.Errorf("doneAt = %v, want 06:57", h.DoneAt)
		}
	}
	// A replay (the first answer was lost) is told once, not twice.
	w.expect(200, "jelle", "POST", "/api/care/handoffs/done", jsonBody(t, obj{"legs": drop, "at": at(-45 * time.Minute)}), nil)
	told := 0
	for _, s := range w.notifier.Sent() {
		if s.User == w.ids["mila"] {
			told++
		}
	}
	if told != 1 {
		t.Errorf("Mila was told %d times", told)
	}
}
