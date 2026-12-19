// @file provider_test.go
// @description Tests of the provider called directly against the fake Graph: delta paging, the delta link and its expiry (410, then a full listing), tombstones, 429 with Retry-After, the refresh token redeemed per resource and persisted as dirty, 412 on a stale If-Match, the calendar list over its pages, a series that keeps its moved and cancelled occurrences through a round trip, an occurrence moved and one cancelled from Harbour, and a recurrence Graph cannot express.
// Used by: go test.
package msgraph_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"harbour/internal/connectors"
	"harbour/internal/connectors/fakes"
)

var calendar = connectors.Remote{ID: "cal-default", Kind: "calendar"}

func (e *env) pull(c *connectors.Conn, cursor string) connectors.PullResult {
	e.t.Helper()
	res, err := e.prov.Pull(ctx, c, calendar, cursor)
	if err != nil {
		e.t.Fatalf("pull: %v", err)
	}
	return res
}

func changeOf(res connectors.PullResult, id string) *connectors.Change {
	for i := range res.Changes {
		if res.Changes[i].RemoteID == id {
			return &res.Changes[i]
		}
	}
	return nil
}

func TestDeltaPagesLinkAndExpiry(t *testing.T) {
	e := newEnv(t)
	c := e.conn()
	events, _ := e.ms.Counts()
	full := e.pull(c, "")
	if !full.Full || full.Cursor == "" || len(full.Changes) != events-1 {
		t.Fatalf("full = %d changes, full %v, cursor %q (want %d)", len(full.Changes), full.Full, full.Cursor, events-1)
	}
	var deltaCalls int
	for _, r := range e.ms.Requests() {
		if strings.HasSuffix(r, "/calendarView/delta") {
			deltaCalls++
		}
	}
	if deltaCalls < 5 {
		t.Errorf("a 411 event calendar should come in pages, got %d request(s)", deltaCalls)
	}
	again := e.pull(c, full.Cursor)
	if again.Full || len(again.Changes) != 0 || again.Cursor == "" {
		t.Fatalf("nothing changed, got %d changes", len(again.Changes))
	}
	e.ms.RenameEvent("ev-week-1", "Dentist Nina, later")
	next := e.pull(c, again.Cursor)
	if len(next.Changes) != 1 || !strings.Contains(string(next.Changes[0].Data), "SUMMARY:Dentist Nina\\, later") {
		t.Fatalf("one rename = %+v", next.Changes)
	}
	e.ms.DeleteEvent("ev-week-2")
	e.ms.DeleteEvent("ev-series")
	del := e.pull(c, next.Cursor)
	if ch := changeOf(del, "ev-week-2"); ch == nil || !ch.Deleted {
		t.Errorf("a deleted event = %+v", del.Changes)
	}
	if ch := changeOf(del, "ev-series"); ch == nil || !ch.Deleted {
		t.Errorf("a deleted series = %+v", del.Changes)
	}

	// An expired delta link is ErrCursorExpired; the framework then lists in full.
	e.ms.ExpireDeltas()
	if _, err := e.prov.Pull(ctx, c, calendar, del.Cursor); !errors.Is(err, connectors.ErrCursorExpired) {
		t.Fatalf("expired link = %v", err)
	}
	if re := e.pull(c, ""); !re.Full || len(re.Changes) != events-3 {
		t.Errorf("relist = %d, want %d", len(re.Changes), events-3)
	}
	// A link that is not Graph's is never followed.
	if _, err := e.prov.Pull(ctx, c, calendar, "https://evil.example/v1.0/me/calendars/x/calendarView/delta"); !errors.Is(err, connectors.ErrCursorExpired) {
		t.Errorf("foreign link = %v", err)
	}
}

func TestThrottleCarriesRetryAfter(t *testing.T) {
	e := newEnv(t)
	c := e.conn()
	// Throttled until this pull has run, so a background check cannot take the only 429.
	e.ms.Throttle(1000)
	_, err := e.prov.Pull(ctx, c, calendar, "")
	e.ms.Throttle(0)
	var rl *connectors.RateLimitedError
	if !errors.As(err, &rl) || rl.After != 2*time.Second {
		t.Errorf("429 = %v", err)
	}
}

func TestTokensAreRedeemedPerResourceAndExpiringOnesRefreshed(t *testing.T) {
	e := newEnv(t)
	c := e.conn()
	graph, err := e.prov.AccessToken(ctx, c, "graph")
	if err != nil || graph == "" {
		t.Fatal(err)
	}
	if c.Tokens.Dirty() {
		t.Error("a token that is still good must not be refreshed")
	}
	outlook, err := e.prov.AccessToken(ctx, c, "outlook")
	if err != nil || !strings.HasPrefix(outlook, "fakems-outlook") || !c.Tokens.Dirty() {
		t.Fatalf("outlook token %q, dirty %v, %v", outlook, c.Tokens.Dirty(), err)
	}
	if !e.ms.ValidOutlookToken("mila@outlook.com", outlook) || e.ms.ValidOutlookToken("mila@outlook.com", graph) {
		t.Error("the Outlook token is for mail and the Graph token is not")
	}
	c.Now = func() time.Time { return msNow().Add(59 * time.Minute) } // expires within 2 minutes
	again, err := e.prov.AccessToken(ctx, c, "graph")
	if err != nil || again == graph {
		t.Errorf("an expiring token must be redeemed again, got %q (was %q), %v", again, graph, err)
	}
	if _, err := e.prov.AccessToken(ctx, c, "other"); err == nil {
		t.Error("only graph and outlook exist")
	}
}

func TestStalePushIsPreconditionFailed(t *testing.T) {
	e := newEnv(t)
	c := e.conn()
	res := e.pull(c, "")
	ch := changeOf(res, "ev-week-1")
	e.ms.RenameEvent("ev-week-1", "Changed behind our back")
	op := connectors.PushOp{Kind: "update", RemoteID: "ev-week-1", IfVersion: ch.Version, Data: ch.Data}
	if _, _, err := e.prov.Push(ctx, c, calendar, op); !errors.Is(err, connectors.ErrPreconditionRemote) {
		t.Fatalf("stale push = %v", err)
	}
	w := e.ms.Writes()
	if len(w) != 1 || w[0].IfMatch != ch.Version {
		t.Errorf("writes = %+v", w)
	}
	if subject(e, "ev-week-1") != "Changed behind our back" {
		t.Error("a refused push changed the event")
	}
}

func TestMovedSeriesKeepsItsExceptionThroughARoundTrip(t *testing.T) {
	e := newEnv(t)
	c := e.conn()
	res := e.pull(c, "")
	ch := changeOf(res, "ev-series")
	text := string(ch.Data)
	for _, want := range []string{"RRULE:FREQ=WEEKLY;BYDAY=TU;WKST=MO", "EXDATE;TZID=Europe/Berlin:20261124T090000", "RECURRENCE-ID;TZID=Europe/Berlin:20261117T090000",
		"DTSTART;TZID=Europe/Berlin:20261117T103000", "SUMMARY:Team stand-up (moved)"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in\n%s", want, text)
		}
	}
	// Edit the series' title in Harbour and push it.
	edited := strings.Replace(text, "SUMMARY:Team stand-up\r\n", "SUMMARY:Team stand-up (renamed)\r\n", 1)
	id, version, err := e.prov.Push(ctx, c, calendar, connectors.PushOp{Kind: "update", RemoteID: "ev-series", IfVersion: ch.Version, Data: []byte(edited)})
	if err != nil || id != "ev-series" {
		t.Fatalf("push = %q %v", id, err)
	}
	var last fakes.MSWrite
	for _, w := range e.ms.Writes() {
		if w.Method == "PATCH" && strings.HasSuffix(w.Path, "/me/events/ev-series") {
			last = w
		}
	}
	if last.Body == nil {
		t.Fatalf("no PATCH of the series: %+v", e.ms.Writes())
	}
	if _, has := last.Body["recurrence"]; has {
		t.Error("an unchanged recurrence must not be sent: Graph drops the exceptions when it is written")
	}
	if _, has := last.Body["start"]; has {
		t.Error("an unchanged start must not be sent")
	}
	if exc := e.ms.EventJSON("ev-series.exc.2026-11-17"); exc == nil || str(exc["subject"]) != "Team stand-up (moved)" {
		t.Fatalf("the exception was lost: %v", exc)
	}
	if subject(e, "ev-series") != "Team stand-up (renamed)" {
		t.Errorf("series title = %q", subject(e, "ev-series"))
	}
	// The next pull sees its own push as already synced: same version, same text.
	back := changeOf(e.pull(c, ""), "ev-series")
	if back.Version != version {
		t.Errorf("version %q after the push, %q on the next pull", version, back.Version)
	}
	if !strings.Contains(string(back.Data), "SUMMARY:Team stand-up (renamed)") || !strings.Contains(string(back.Data), "RECURRENCE-ID;TZID=Europe/Berlin:20261117T090000") ||
		!strings.Contains(string(back.Data), "EXDATE;TZID=Europe/Berlin:20261124T090000") {
		t.Errorf("round trip lost something:\n%s", back.Data)
	}

	// Move one more occurrence and cancel another, from Harbour.
	more := strings.Replace(string(back.Data), "END:VCALENDAR", "BEGIN:VEVENT\r\nUID:040000008200E00074C5B7101A82E008fakems-ev-series@outlook.com\r\nDTSTAMP:20261102T080000Z\r\n"+
		"RECURRENCE-ID;TZID=Europe/Berlin:20261201T090000\r\nDTSTART;TZID=Europe/Berlin:20261201T140000\r\nDTEND;TZID=Europe/Berlin:20261201T141500\r\nSUMMARY:Team stand-up (afternoon)\r\nEND:VEVENT\r\nEND:VCALENDAR", 1)
	more = strings.Replace(more, "EXDATE;TZID=Europe/Berlin:20261124T090000", "EXDATE;TZID=Europe/Berlin:20261124T090000\r\nEXDATE;TZID=Europe/Berlin:20261208T090000", 1)
	if _, _, err := e.prov.Push(ctx, c, calendar, connectors.PushOp{Kind: "update", RemoteID: "ev-series", IfVersion: back.Version, Data: []byte(more)}); err != nil {
		t.Fatal(err)
	}
	moved := e.ms.EventJSON("ev-series.exc.2026-12-01")
	if moved == nil || str(moved["subject"]) != "Team stand-up (afternoon)" || str(sub(moved, "start")["dateTime"]) != "2026-12-01T13:00:00.0000000" {
		t.Errorf("the new exception = %v", moved)
	}
	final := changeOf(e.pull(c, ""), "ev-series")
	for _, want := range []string{"EXDATE;TZID=Europe/Berlin:20261208T090000", "RECURRENCE-ID;TZID=Europe/Berlin:20261201T090000", "SUMMARY:Team stand-up (afternoon)", "RECURRENCE-ID;TZID=Europe/Berlin:20261117T090000"} {
		if !strings.Contains(string(final.Data), want) {
			t.Errorf("missing %q after the second push:\n%s", want, final.Data)
		}
	}
}

func TestEventsCreatedAndDeletedFromHarbour(t *testing.T) {
	e := newEnv(t)
	c := e.conn()
	text := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:x@harbour.test\r\nDTSTAMP:20261101T080000Z\r\nDTSTART;VALUE=DATE:20261125\r\nDTEND;VALUE=DATE:20261126\r\n" +
		"SUMMARY:Holiday\r\nDESCRIPTION:Plain\\, simple\r\nLOCATION:Texel\r\nCATEGORIES:Family\r\nBEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-P1D\r\nEND:VALARM\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	id, version, err := e.prov.Push(ctx, c, calendar, connectors.PushOp{Kind: "create", Data: []byte(text)})
	if err != nil || !strings.HasPrefix(id, "ev-new-") || version == "" {
		t.Fatalf("create = %q %q %v", id, version, err)
	}
	j := e.ms.EventJSON(id)
	if j["isAllDay"] != true || str(j["subject"]) != "Holiday" || str(sub(j, "location")["displayName"]) != "Texel" || j["reminderMinutesBeforeStart"] != 1440 {
		t.Errorf("created = %v", j)
	}
	// A recurrence Graph cannot express becomes a single event on create and is left alone on update.
	odd := strings.Replace(text, "SUMMARY:Holiday", "RRULE:FREQ=HOURLY\r\nSUMMARY:Odd", 1)
	oid, _, err := e.prov.Push(ctx, c, calendar, connectors.PushOp{Kind: "create", Data: []byte(odd)})
	if err != nil || e.ms.EventJSON(oid)["recurrence"] != nil {
		t.Fatalf("odd create = %v %v", err, e.ms.EventJSON(oid))
	}
	n := len(e.ms.Writes())
	if rid, rv, err := e.prov.Push(ctx, c, calendar, connectors.PushOp{Kind: "update", RemoteID: oid, IfVersion: "v1", Data: []byte(odd)}); err != nil || rid != oid || rv != "v1" || len(e.ms.Writes()) != n {
		t.Errorf("odd update = %q %q %v (writes %d -> %d)", rid, rv, err, n, len(e.ms.Writes()))
	}
	if _, _, err := e.prov.Push(ctx, c, calendar, connectors.PushOp{Kind: "delete", RemoteID: id, IfVersion: version}); err != nil || subject(e, id) != "<gone>" {
		t.Errorf("delete = %v", err)
	}
	// Deleting what is gone is fine.
	if _, _, err := e.prov.Push(ctx, c, calendar, connectors.PushOp{Kind: "delete", RemoteID: id, IfVersion: version}); err != nil {
		t.Errorf("second delete = %v", err)
	}
}

func TestGraphErrorsBecomeTheFrameworksStates(t *testing.T) {
	e := newEnv(t)
	c := e.conn()
	e.ms.Down(true)
	if _, err := e.prov.Pull(ctx, c, calendar, ""); !errors.Is(err, connectors.ErrUnreachable) {
		t.Errorf("down = %v", err)
	}
	e.ms.Down(false)
	e.ms.Revoke()
	if _, err := e.prov.Pull(ctx, c, calendar, ""); !errors.Is(err, connectors.ErrRevoked) {
		t.Errorf("revoked = %v", err)
	}
	if res, err := e.prov.Revoke(ctx, c); err != nil || res != connectors.ForgetOnly {
		t.Errorf("Revoke = %v %v", res, err)
	}
}

func TestCalendarListFollowsNextLink(t *testing.T) {
	e := newEnv(t)
	c := e.conn()
	e.ms.CalendarPage = 1 // one calendar per page: the second comes through @odata.nextLink
	remotes, err := e.prov.Collections(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range remotes {
		if r.Kind == "calendar" {
			names = append(names, r.Name)
		}
	}
	if strings.Join(names, ",") != "Calendar,Birthdays" {
		t.Errorf("calendars = %v, want both pages", names)
	}
}
