// @file reminders_test.go
// @description Tests of event reminders by push on the seeded household with a fake clock and a recording pusher: a reminder rings once even when the job runs twice, to the people an event is for (a Family event for nobody to the adults only, never a kid), an alarm of -P1D keeps its clock time across the autumn DST change, nothing for someone who sees the event only as Busy, an event that moved rings again at its new time, and the query plans use their indexes.
package calendar_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/calendar"
	"harbour/internal/push"
	"harbour/internal/testutil"
)

type told struct {
	user string
	n    push.Notification
}

type recPusher struct {
	mu    sync.Mutex
	names map[string]string // user id to first name
	users []string
	got   []told
}

func (r *recPusher) UsersWith(string) ([]string, error) { return r.users, nil }

func (r *recPusher) Notify(_ context.Context, user string, n push.Notification) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, told{user, n})
	return "push", nil
}

// titles returns the titles each person was told.
func (r *recPusher) titles() map[string][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string][]string{}
	for _, t := range r.got {
		out[r.names[t.user]] = append(out[r.names[t.user]], t.n.Title)
	}
	return out
}

func (w *world) reminders(who ...string) *recPusher {
	rec := &recPusher{names: map[string]string{}}
	for _, name := range who {
		rec.names[w.ids[name]] = name
		rec.users = append(rec.users, w.ids[name])
	}
	w.svc.SetPush(rec)
	return rec
}

func (w *world) clock(t time.Time) { calendar.Now = func() time.Time { return t } }

func (w *world) send() {
	w.t.Helper()
	if err := w.svc.SendReminders(context.Background()); err != nil {
		w.t.Fatal(err)
	}
}

// alarmEvent is a one-off event at 9 November 08:00 Amsterdam time with an alarm 19 minutes before (07:41, inside the last 2 minutes of the fake 07:42).
func alarmEvent(uid, summary, extra, trigger, start string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:20261101T080000Z\r\n" +
		"DTSTART;TZID=Europe/Amsterdam:" + start + "\r\nDURATION:PT1H\r\nSUMMARY:" + summary + "\r\nLOCATION:The pool\r\n" + extra +
		"BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:" + trigger + "\r\nDESCRIPTION:x\r\nEND:VALARM\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
}

func TestReminderRingsOnceForThePeopleTheEventIsFor(t *testing.T) {
	w := newWorld(t)
	rec := w.reminders("jelle", "mila", "nina")
	w.put(w.collection("", "family").ID, "swim.ics", alarmEvent("swim@test", "Swim", "X-HARBOUR-FOR:"+w.ids["mila"]+"\r\n", "-PT19M", "20261109T080000"))
	w.send()
	w.send() // the job runs again a minute later: nothing more
	got := rec.titles()
	if len(got["mila"]) != 1 || len(got) != 1 {
		t.Fatalf("told %v, want only Mila, once", got)
	}
	n := rec.got[0].n
	if n.Kind != "reminder" || !n.NoMail || n.Body != "08:00 · The pool" || !strings.HasPrefix(n.URL, "/calendar?date=2026-11-09&event=") || !strings.HasPrefix(n.Tag, "rem-") {
		t.Errorf("notice = %+v", n)
	}
	// Outside the last two minutes, nothing rings.
	w.clock(time.Date(2026, 11, 9, 7, 50, 0, 0, time.FixedZone("CET", 3600)))
	w.send()
	if len(rec.got) != 1 {
		t.Errorf("a late alarm rang: %v", rec.titles())
	}
}

func TestReminderOfAFamilyEventForNobodyGoesToTheAdults(t *testing.T) {
	w := newWorld(t)
	rec := w.reminders("jelle", "mila", "nina", "tim")
	w.put(w.collection("", "family").ID, "all.ics", alarmEvent("all@test", "Dinner at Oma's", "", "-PT19M", "20261109T080000"))
	w.send()
	got := rec.titles()
	if len(got["jelle"]) != 1 || len(got["mila"]) != 1 || len(got["nina"])+len(got["tim"]) != 0 {
		t.Errorf("told %v, want both adults and no kid", got)
	}
}

func TestReminderOfAKidsOwnEventGoesToTheKid(t *testing.T) {
	w := newWorld(t)
	rec := w.reminders("nina")
	w.put(w.collection("", "family").ID, "nina.ics", alarmEvent("nina@test", "Choir", "X-HARBOUR-FOR:"+w.ids["nina"]+"\r\n", "-PT19M", "20261109T080000"))
	w.send()
	if len(rec.titles()["nina"]) != 1 {
		t.Errorf("told %v, want Nina once", rec.titles())
	}
}

func TestNothingRingsForSomeoneWhoSeesTheEventOnlyAsBusy(t *testing.T) {
	w := newWorld(t)
	// Jelle's personal calendar shows only Busy to the helper; the event names Opa, so he would be in its lanes.
	rec := w.reminders("opa", "oma")
	w.put(w.collection("jelle", "personal").ID, "private.ics", alarmEvent("private@test", "Surprise", "X-HARBOUR-FOR:"+w.ids["opa"]+","+w.ids["oma"]+"\r\n", "-PT19M", "20261109T080000"))
	w.send()
	if got := rec.titles(); len(got) != 0 {
		t.Errorf("told %v, want nobody", got)
	}
}

func TestAnAlarmOfOneDayKeepsItsClockTimeAcrossTheDSTChange(t *testing.T) {
	w := newWorld(t)
	rec := w.reminders("mila")
	// 25 October 2026 09:00 is after the clocks went back; -P1D is Saturday 24 October 09:00 CEST, 07:00 UTC (24 hours before would be 10:00 CEST).
	w.put(w.collection("", "family").ID, "dst.ics", alarmEvent("dst@test", "Brunch", "X-HARBOUR-FOR:"+w.ids["mila"]+"\r\n", "-P1D", "20261025T090000"))
	w.clock(time.Date(2026, 10, 24, 7, 1, 0, 0, time.UTC))
	w.send()
	if len(rec.titles()["mila"]) != 1 {
		t.Fatalf("told %v, want the brunch at 09:00 CEST", rec.titles())
	}
	w.clock(time.Date(2026, 10, 24, 8, 1, 0, 0, time.UTC)) // 24 hours before 09:00 CET
	w.send()
	if len(rec.got) != 1 {
		t.Errorf("rang a second time: %v", rec.titles())
	}
}

func TestAnEventThatMovedAfterItRangRingsAtItsNewTime(t *testing.T) {
	w := newWorld(t)
	rec := w.reminders("mila")
	fam := w.collection("", "family").ID
	extra := "X-HARBOUR-FOR:" + w.ids["mila"] + "\r\n"
	w.put(fam, "move.ics", alarmEvent("move@test", "Dentist", extra, "-PT19M", "20261109T080000"))
	w.send()
	w.put(fam, "move.ics", alarmEvent("move@test", "Dentist", extra, "-PT19M", "20261109T100000")) // moved two hours later
	w.send()                                                                                       // 07:42: its alarm (09:41) has not come
	if len(rec.got) != 1 {
		t.Fatalf("told %v before the new time", rec.titles())
	}
	w.clock(time.Date(2026, 11, 9, 9, 41, 0, 0, time.FixedZone("CET", 3600)))
	w.send()
	w.send()
	if len(rec.got) != 2 {
		t.Errorf("told %v, want a second reminder at 09:41", rec.titles())
	}
}

func TestPurgeKeepsRecentRemindersOnly(t *testing.T) {
	w := newWorld(t)
	rec := w.reminders("mila")
	w.put(w.collection("", "family").ID, "p.ics", alarmEvent("p@test", "Swim", "X-HARBOUR-FOR:"+w.ids["mila"]+"\r\n", "-PT19M", "20261109T080000"))
	w.send()
	w.clock(time.Date(2026, 12, 20, 7, 42, 0, 0, time.UTC))
	n, err := w.svc.PurgeReminders(context.Background())
	if err != nil || n != 1 || len(rec.got) != 1 {
		t.Errorf("purged %d (%v)", n, err)
	}
}

func TestReminderQueryPlans(t *testing.T) {
	w := newWorld(t)
	for query, index := range map[string]string{
		"DELETE FROM push_reminders WHERE sentAt < {:t}":                                                          "idx_push_reminders_sent",
		"SELECT id FROM push_reminders WHERE `user` = {:t} AND object = {:t} AND instance = {:t} AND `at` = {:t}": "idx_push_reminders_once",
	} {
		if plan := testutil.ExplainPlan(t, w.srv.App, query, dbx.Params{"t": "x"}); !strings.Contains(plan, index) {
			t.Errorf("%s: plan without %s: %s", query, index, plan)
		}
	}
}
