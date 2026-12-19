// @file icsfeed_test.go
// @description Tests of the ICS feed connector against the fake feed server: 48 checks of an unchanged feed make 48 requests, 48 304s and no write; a feed without validators and an unchanged body writes nothing; X-PUBLISHED-TTL and REFRESH-INTERVAL become the suggestion; free/busy-only feeds; changes and removals; a link that is no calendar, too large or down; the sealed link; big feeds.
// Used by: go test.
package icsfeed_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/connectors"
	"harbour/internal/connectors/fakes"
	"harbour/internal/connectors/icsfeed"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

var ctx = context.Background()

type env struct {
	t     *testing.T
	app   core.App
	store *calstore.Store
	reg   *connectors.Registry
	set   *fakes.Set
	jelle *core.Record
	now   time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	e := &env{t: t, app: app, set: fakes.New(), now: time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)}
	e.jelle = testutil.CreateAdmin(t, app, "jelle@example.com")
	e.store = calstore.New(app)
	vis := visibility.New(app, e.store)
	if err := e.store.EnsureFamilySpace(ctx); err != nil {
		t.Fatal(err)
	}
	if err := e.store.EnsurePersonCollections(ctx, e.jelle); err != nil {
		t.Fatal(err)
	}
	e.reg = connectors.New(app, e.store, vis, connectors.Options{Transport: e.set.Transport(), Now: func() time.Time { return e.now }})
	e.reg.Register(icsfeed.New())
	return e
}

func (e *env) collection(connector string) *calstore.Collection {
	e.t.Helper()
	var id string
	if err := e.app.DB().NewQuery("SELECT id FROM dav_collections WHERE connector = {:c}").Bind(map[string]any{"c": connector}).Row(&id); err != nil {
		e.t.Fatal(err)
	}
	c, err := e.store.Collection(ctx, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

func (e *env) create(url, name string) *core.Record {
	e.t.Helper()
	rec, err := e.reg.CreateICS(ctx, e.jelle, connectors.ICSSpec{URL: url, Name: name})
	if err != nil {
		e.t.Fatalf("CreateICS: %v", err)
	}
	return rec
}

func (e *env) check(id string) connectors.Stats {
	e.t.Helper()
	e.now = e.now.Add(30 * time.Minute)
	st, err := e.reg.Sync(ctx, id)
	if err != nil {
		e.t.Fatalf("Sync: %v", err)
	}
	return st
}

func feedText(events ...string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\n" + strings.Join(events, "") + "END:VCALENDAR\r\n"
}

func event(uid, summary string) string {
	return "BEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:20261101T080000Z\r\nDTSTART:20261117T100000Z\r\nDTEND:20261117T110000Z\r\nSUMMARY:" + summary + "\r\nEND:VEVENT\r\n"
}

func TestFortyEightChecksOfAnUnchangedFeed(t *testing.T) {
	e := newEnv(t)
	rec := e.create(fakes.WorkFeedURL, "Work")
	c := e.collection(rec.Id)
	if c.Source != "ics" || !c.Work || !c.LeaveOut || c.Owner != e.jelle.Id {
		t.Fatalf("collection = %+v", c)
	}
	objs, _ := e.store.List(ctx, c.ID, true)
	if len(objs) != 7 {
		t.Fatalf("the feed gave %d objects, want 7 (six meetings and the stand-up)", len(objs))
	}
	var standup string
	for _, o := range objs {
		if strings.Contains(string(o.Data), "stand-up") {
			standup = string(o.Data)
		}
	}
	if !strings.Contains(standup, "BEGIN:VTIMEZONE") || !strings.Contains(standup, "TZID=Europe/Amsterdam") || !strings.Contains(standup, "RRULE:FREQ=WEEKLY") {
		t.Errorf("the stand-up lost its zone or rule:\n%s", standup)
	}
	if got := e.set.ICS.Requests(); got != 1 {
		t.Fatalf("requests after the first download = %d", got)
	}
	modseq, etags := c.Modseq, map[string]string{}
	for _, o := range objs {
		etags[o.Href] = o.ETag
	}

	for i := 0; i < 48; i++ {
		if st := e.check(rec.Id); st.Any() || st.Status != 304 {
			t.Fatalf("check %d: %+v", i, st)
		}
	}
	if got := e.set.ICS.Requests(); got != 49 {
		t.Errorf("requests = %d, want 49 (1 + 48)", got)
	}
	if got := e.set.ICS.NotModified(); got != 48 {
		t.Errorf("304s = %d, want 48", got)
	}
	again, _ := e.store.Collection(ctx, c.ID)
	if again.Modseq != modseq {
		t.Errorf("the modseq moved from %d to %d", modseq, again.Modseq)
	}
	after, _ := e.store.List(ctx, c.ID, false)
	for _, o := range after {
		if etags[o.Href] != o.ETag {
			t.Errorf("%s changed", o.Href)
		}
	}
	h, _ := e.reg.History(rec.Id)
	if len(h) != 49 || h[0].Status != 304 || h[0].Result != "unchanged" {
		t.Errorf("history[0] = %+v of %d", h[0], len(h))
	}
	v, _ := e.reg.Full(ctx, e.reload(rec.Id))
	if v.Feed == nil || v.Feed.LastStatus != 304 || v.Feed.Every != "30m" || v.Feed.During != "workdays" || v.Feed.LastCheckedAt == "" {
		t.Errorf("feed view = %+v", v.Feed)
	}
	if v.State != "ok" || v.Account != "outlook.office365.com" {
		t.Errorf("view = %s %q", v.State, v.Account)
	}
	raw, _ := json.Marshal(v)
	if strings.Contains(string(raw), "fake0000") || strings.Contains(e.reload(rec.Id).GetString("tokens"), "fake0000") {
		t.Error("the feed link leaked into the view or the column")
	}
	if !strings.Contains(v.Feed.Display, "calendar.ics") || strings.Contains(v.Feed.Display, "fake0000") {
		t.Errorf("display = %q", v.Feed.Display)
	}
}

func (e *env) reload(id string) *core.Record {
	e.t.Helper()
	rec, err := e.app.FindRecordById("connectors", id)
	if err != nil {
		e.t.Fatal(err)
	}
	return rec
}

func TestFeedWithoutValidatorsAndAnUnchangedBodyWritesNothing(t *testing.T) {
	e := newEnv(t)
	url := "https://plain.fake.harbour.test/cal.ics"
	e.set.ICS.Set(url, feedText(event("a@t", "One"), event("b@t", "Two")))
	e.set.ICS.NoValidators(url, true)
	rec := e.create(url, "Plain")
	c := e.collection(rec.Id)
	for i := 0; i < 5; i++ {
		if st := e.check(rec.Id); st.Any() || st.Status != 200 {
			t.Fatalf("check %d: %+v", i, st)
		}
	}
	if got := e.set.ICS.Requests(); got != 6 {
		t.Errorf("requests = %d, want 6", got)
	}
	if e.set.ICS.NotModified() != 0 {
		t.Error("a feed without validators answered 304")
	}
	if again, _ := e.store.Collection(ctx, c.ID); again.Modseq != c.Modseq {
		t.Errorf("the modseq moved from %d to %d", c.Modseq, again.Modseq)
	}
}

func TestSuggestedIntervalFromTheFeed(t *testing.T) {
	for i, c := range []struct{ line, want string }{
		{"X-PUBLISHED-TTL:PT1H\r\n", "1h"},
		{"REFRESH-INTERVAL;VALUE=DURATION:P1D\r\n", "1d"},
		{"X-PUBLISHED-TTL:PT20M\r\n", "15m"},
		{"X-PUBLISHED-TTL:PT50M\r\n", "1h"},
		{"X-PUBLISHED-TTL:PT4H\r\n", "3h"},
		{"", ""},
	} {
		e := newEnv(t)
		url := fmt.Sprintf("https://ttl%d.fake.harbour.test/cal.ics", i)
		text := strings.Replace(feedText(event("a@t", "One")), "VERSION:2.0\r\n", "VERSION:2.0\r\n"+c.line, 1)
		e.set.ICS.Set(url, text)
		rec := e.create(url, "TTL")
		v, _ := e.reg.Full(ctx, rec)
		got := ""
		if v.Feed.SuggestedEvery != nil {
			got = *v.Feed.SuggestedEvery
		}
		if got != c.want {
			t.Errorf("%q: suggestedEvery = %q, want %q", strings.TrimSpace(c.line), got, c.want)
		}
		if v.Schedule.Every != "30m" {
			t.Error("the suggestion changed the person's choice")
		}
	}
}

func TestBusyOnlyFeed(t *testing.T) {
	e := newEnv(t)
	url := "https://busy.fake.harbour.test/cal.ics"
	e.set.ICS.Set(url, feedText(event("a@t", "Busy"), event("b@t", "Bezet")))
	v, _ := e.reg.Full(ctx, e.create(url, "Busy"))
	if v.Feed.Details != "busy" {
		t.Errorf("details = %q, want busy", v.Feed.Details)
	}
	e2 := newEnv(t)
	v, _ = e2.reg.Full(ctx, e2.create(fakes.WorkFeedURL, "Work"))
	if v.Feed.Details != "all" {
		t.Errorf("details = %q, want all", v.Feed.Details)
	}
}

func TestFeedChangesAndRemovals(t *testing.T) {
	e := newEnv(t)
	url := "https://changing.fake.harbour.test/cal.ics"
	e.set.ICS.Set(url, feedText(event("a@t", "One"), event("b@t", "Two"), event("c@t", "Three")))
	rec := e.create(url, "Changing")
	c := e.collection(rec.Id)
	e.set.ICS.Set(url, feedText(event("a@t", "One"), event("b@t", "Two (moved)"), event("d@t", "Four")))
	st := e.check(rec.Id)
	if st.Added != 1 || st.Changed != 1 || st.Removed != 1 {
		t.Fatalf("stats = %+v", st)
	}
	if _, err := e.store.ObjectByUID(ctx, c.ID, "c@t"); !errors.Is(err, calstore.ErrNotFound) {
		t.Errorf("c@t = %v", err)
	}
	if o, err := e.store.ObjectByUID(ctx, c.ID, "b@t"); err != nil || !strings.Contains(string(o.Data), "moved") {
		t.Errorf("b@t = %v", err)
	}
	if st := e.check(rec.Id); st.Any() {
		t.Errorf("an unchanged second check changed %+v", st)
	}
}

func TestNotACalendarTooLargeAndDown(t *testing.T) {
	e := newEnv(t)
	html := "https://html.fake.harbour.test/page"
	e.set.ICS.Set(html, "<html>not a calendar</html>")
	if _, err := e.reg.CreateICS(ctx, e.jelle, connectors.ICSSpec{URL: html}); !errors.Is(err, connectors.ErrNotCalendar) {
		t.Errorf("an html page = %v", err)
	}
	huge := "https://huge.fake.harbour.test/cal.ics"
	e.set.ICS.Set(huge, feedText()+strings.Repeat("X-FILLER:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\r\n", 150000))
	if _, err := e.reg.CreateICS(ctx, e.jelle, connectors.ICSSpec{URL: huge}); !errors.Is(err, connectors.ErrTooLarge) {
		t.Errorf("a feed over 10 MiB = %v", err)
	}
	var n int
	_ = e.app.DB().NewQuery("SELECT (SELECT COUNT(*) FROM connectors) + (SELECT COUNT(*) FROM dav_collections WHERE source = 'ics')").Row(&n)
	if n != 0 {
		t.Errorf("a refused link left %d rows behind", n)
	}
	for _, bad := range []string{"ftp://x.fake.harbour.test/a.ics", "not a url", "http://x.fake.harbour.test/a.ics", ""} {
		var ve *connectors.ValidationError
		if _, err := e.reg.CreateICS(ctx, e.jelle, connectors.ICSSpec{URL: bad}); !errors.As(err, &ve) {
			t.Errorf("%q = %v, want a validation error", bad, err)
		}
	}

	rec := e.create(fakes.WorkFeedURL, "Work")
	e.set.ICS.Down(true)
	for i := 0; i < 3; i++ {
		e.now = e.now.Add(30 * time.Minute)
		if _, err := e.reg.Sync(ctx, rec.Id); !errors.Is(err, connectors.ErrUnreachable) {
			t.Fatalf("sync %d = %v", i, err)
		}
	}
	v, _ := e.reg.Full(ctx, e.reload(rec.Id))
	if v.State != "failing" || v.StateWords != "Work not reachable" {
		t.Errorf("state = %s %q", v.State, v.StateWords)
	}
	e.set.ICS.Down(false)
	e.check(rec.Id)
	if v, _ := e.reg.Full(ctx, e.reload(rec.Id)); v.State != "ok" {
		t.Errorf("state after the feed came back = %s", v.State)
	}
}

func TestBigFeedAndWebcal(t *testing.T) {
	e := newEnv(t)
	var b strings.Builder
	for i := 0; i < 4000; i++ {
		b.WriteString(event(fmt.Sprintf("uid-%d@t", i), "A meeting with a long enough title to make this feed bigger than the parser's one megabyte limit "+strings.Repeat("x", 120)))
	}
	text := feedText(b.String(), "BEGIN:VTODO\r\nUID:todo@t\r\nSUMMARY:A task\r\nEND:VTODO\r\n")
	if len(text) < 1<<20 {
		t.Fatalf("test feed is only %d bytes", len(text))
	}
	e.set.ICS.Set("https://big.fake.harbour.test/cal.ics", text)
	rec, err := e.reg.CreateICS(ctx, e.jelle, connectors.ICSSpec{URL: "webcal://big.fake.harbour.test/cal.ics"})
	if err != nil {
		t.Fatal(err)
	}
	c := e.collection(rec.Id)
	if n := len(mustList(t, e, c.ID)); n != 4000 {
		t.Errorf("%d objects, want 4000 (the task is skipped)", n)
	}
	if got := e.reload(rec.Id).GetString("account"); !strings.HasPrefix(got, "big.fake.harbour.test") {
		t.Errorf("account = %q", got)
	}
}

func mustList(t *testing.T, e *env, id string) []calstore.Object {
	t.Helper()
	l, err := e.store.List(ctx, id, false)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestReplaceTheLink(t *testing.T) {
	e := newEnv(t)
	other := "https://other.fake.harbour.test/cal.ics"
	e.set.ICS.Set(other, feedText(event("z@t", "Elsewhere")))
	rec := e.create(fakes.WorkFeedURL, "Work")
	c := e.collection(rec.Id)
	if err := e.reg.ReplaceFeedURL(ctx, rec, other); err != nil {
		t.Fatal(err)
	}
	objs := mustList(t, e, c.ID)
	if len(objs) != 1 || objs[0].UID != "z@t" {
		t.Errorf("objects after replacing the link = %+v", objs)
	}
	var ve *connectors.ValidationError
	if err := e.reg.ReplaceFeedURL(ctx, rec, "http://nope"); !errors.As(err, &ve) {
		t.Errorf("a bad link = %v", err)
	}
}

func TestFamilyFeedIsForAdultsAndShared(t *testing.T) {
	e := newEnv(t)
	url := "https://school.fake.harbour.test/closed.ics"
	e.set.ICS.Set(url, feedText(event("closed@t", "School closed")))
	rec, err := e.reg.CreateICS(ctx, e.jelle, connectors.ICSSpec{URL: url, Name: "School", For: "family"})
	if err != nil {
		t.Fatal(err)
	}
	c := e.collection(rec.Id)
	if c.Owner != "" || c.Work || c.LeaveOut {
		t.Errorf("family feed collection = %+v", c)
	}
	kid := testutil.CreateKid(t, e.app, "kid@example.com")
	var ve *connectors.ValidationError
	if _, err := e.reg.CreateICS(ctx, kid, connectors.ICSSpec{URL: url + "?x=1", For: "family"}); !errors.As(err, &ve) {
		t.Errorf("a kid adding a family feed = %v", err)
	}
}
