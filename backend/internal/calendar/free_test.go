// @file free_test.go
// @description Tests of the slot engine behind GET /api/calendar/free: hours and the workdays switch, busy time at the caller's own level (a leaveOut work calendar, a kid), a day across the clocks changing, and the bad parameters.
package calendar_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/household"
	"harbour/internal/visibility"
)

type freeAnswer struct {
	Slots []struct{ Start, End string }
}

func (w *world) free(who, query string) freeAnswer {
	w.t.Helper()
	var out freeAnswer
	if code := w.call(who, "GET", "/api/calendar/free?"+query, "", &out); code != 200 {
		w.t.Fatalf("free %s: %d", query, code)
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestFreeSlotsStayInsideTheHoursAndSkipBusyTime(t *testing.T) {
	w := newWorld(t)
	got := w.free("jelle", "from=2026-11-10&days=1&minutes=60")
	if len(got.Slots) == 0 {
		t.Fatal("no slots")
	}
	type span struct{ a, b time.Time }
	var busy []span
	for _, in := range w.h3("jelle").Instances {
		if in.AllDay || len(in.Lanes) > 0 && !contains(in.Lanes, w.ids["jelle"]) {
			continue
		}
		a, _ := time.Parse(time.RFC3339, in.Start)
		b, _ := time.Parse(time.RFC3339, in.End)
		busy = append(busy, span{a, b})
	}
	for _, s := range got.Slots {
		a, _ := time.Parse(time.RFC3339, s.Start)
		b, _ := time.Parse(time.RFC3339, s.End)
		if a.Hour() < 8 || b.Hour() > 20 || (b.Hour() == 20 && b.Minute() > 0) || b.Sub(a) < time.Hour {
			t.Errorf("slot %v is outside the hours or too short", s)
		}
		for _, x := range busy {
			if a.Before(x.b) && x.a.Before(b) {
				t.Errorf("slot %v overlaps busy %v", s, x)
			}
		}
	}
}

func TestFreeSlotsWorkdaysOnlyAndOwnHours(t *testing.T) {
	w := newWorld(t)
	// 14 and 15 November 2026 are a Saturday and a Sunday.
	if got := w.free("jelle", "from=2026-11-14&days=2&workdays=1"); len(got.Slots) != 0 {
		t.Errorf("weekend with workdays = %v", got.Slots)
	}
	if got := w.free("jelle", "from=2026-11-14&days=2"); len(got.Slots) < 2 || !strings.Contains(got.Slots[0].Start, "T08:00:00") || !strings.Contains(got.Slots[len(got.Slots)-1].End, "T20:00:00") {
		t.Errorf("weekend = %v", got.Slots)
	}
	if got := w.free("jelle", "from=2026-11-15&days=1&start=10:00&end=11:00&minutes=30"); len(got.Slots) != 1 || !strings.Contains(got.Slots[0].Start, "T10:00:00") || !strings.Contains(got.Slots[0].End, "T11:00:00") {
		t.Errorf("own hours = %v", got.Slots)
	}
	for _, bad := range []string{"from=nope", "start=25:00", "end=7", "start=12:00&end=11:00"} {
		if code, _, _ := w.do("jelle", "GET", "/api/calendar/free?"+bad, ""); code != 400 {
			t.Errorf("%s = %d", bad, code)
		}
	}
	if code, _, _ := w.do("nobody", "GET", "/api/calendar/free", ""); code != 401 && code != 403 {
		t.Errorf("signed out = %d", code)
	}
}

// A tentative event on a leaveOut work calendar holds the day back for its owner only; a kid is asked as a kid.
func TestFreeSlotsFollowTheCallersLevelOfALeaveOutCalendar(t *testing.T) {
	w := newWorld(t)
	work := w.collection("jelle", "work")
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VEVENT\r\nUID:work-1@test\r\nDTSTAMP:20261101T080000Z\r\nDTSTART;TZID=Europe/Amsterdam:20261111T080000\r\nDTEND;TZID=Europe/Amsterdam:20261111T200000\r\nSUMMARY:Offsite\r\nSTATUS:TENTATIVE\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if _, err := w.store.Put(context.Background(), work.ID, "work-1.ics", []byte(ics), calstore.PutOptions{Via: "connector"}); err != nil {
		t.Fatal(err)
	}
	q := "from=2026-11-11&days=1&minutes=30&people=" + w.ids["jelle"]
	if got := w.free("jelle", q); len(got.Slots) != 0 {
		t.Errorf("jelle sees their own day as free: %v", got.Slots)
	}
	if got := w.free("mila", q); len(got.Slots) == 0 {
		t.Errorf("a tentative event on a leaveOut calendar is hidden from mila: %v", got.Slots)
	}
	// Tim is a kid and cannot sign in, so ask the engine as Tim.
	kid := visibility.Viewer{Kind: "user", User: w.ids["tim"], Role: household.RoleKid}
	spans, err := w.svc.FreeSlots(context.Background(), kid, calendar.FreeQuery{From: "2026-11-11", Days: 1, Minutes: 30, People: []string{w.ids["jelle"]}, Max: 10,
		Hours: func(time.Weekday) (int, int, bool) { return 8 * 60, 20 * 60, true }})
	if err != nil || len(spans) == 0 {
		t.Errorf("tim must not learn of a left-out event: %v %v", spans, err)
	}
}

// An all-day event busies its whole days for the people in its lanes, unless it is marked free.
func TestFreeSlotsCountAnAllDayEventAsBusyOnlyWhenOpaque(t *testing.T) {
	w := newWorld(t)
	personal := w.collection("jelle", "personal")
	ev := func(uid, extra string) string {
		return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "@test\r\nDTSTAMP:20261101T080000Z\r\nDTSTART;VALUE=DATE:20261112\r\nDTEND;VALUE=DATE:20261113\r\nSUMMARY:Day off\r\n" + extra + "END:VEVENT\r\nEND:VCALENDAR\r\n"
	}
	q := "from=2026-11-12&days=1&minutes=30"
	if got := w.free("jelle", q); len(got.Slots) == 0 {
		t.Fatalf("the day should be free to begin with")
	}
	if _, err := w.store.Put(context.Background(), personal.ID, "off-free.ics", []byte(ev("off-free", "TRANSP:TRANSPARENT\r\n")), calstore.PutOptions{Via: "connector"}); err != nil {
		t.Fatal(err)
	}
	if got := w.free("jelle", q); len(got.Slots) == 0 {
		t.Errorf("an all-day event marked free held the day back: %v", got.Slots)
	}
	if _, err := w.store.Put(context.Background(), personal.ID, "bin.ics", []byte(ev("bin", "")), calstore.PutOptions{Via: "connector"}); err != nil {
		t.Fatal(err)
	}
	if got := w.free("jelle", q); len(got.Slots) == 0 {
		t.Errorf("an all-day event without TRANSP held the day back: %v", got.Slots)
	}
	if _, err := w.store.Put(context.Background(), personal.ID, "off.ics", []byte(ev("off", "TRANSP:OPAQUE\r\n")), calstore.PutOptions{Via: "connector"}); err != nil {
		t.Fatal(err)
	}
	if got := w.free("jelle", q); len(got.Slots) != 0 {
		t.Errorf("a day off left free time: %v", got.Slots)
	}
	if got := w.free("jelle", "from=2026-11-13&days=1&minutes=30"); len(got.Slots) == 0 {
		t.Errorf("the day after a day off is not free")
	}
}

func TestFreeSlotsAcrossTheClocksChanging(t *testing.T) {
	w := newWorld(t)
	// The clocks go forward at 02:00 on Sunday 28 March 2027.
	got := w.free("mila", "from=2027-03-27&days=2")
	if len(got.Slots) != 2 {
		t.Fatalf("slots = %v", got.Slots)
	}
	for i, off := range []string{"+01:00", "+02:00"} {
		if got.Slots[i].Start[11:] != "08:00:00"+off || got.Slots[i].End[11:] != "20:00:00"+off {
			t.Errorf("day %d = %v, want 08:00 to 20:00 %s", i, got.Slots[i], off)
		}
	}
}
