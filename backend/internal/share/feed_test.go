// @file feed_test.go
// @description Tests of a calendar published as a link: who may publish, the secret address that serves an .ics without a sign-in, busy-only hiding titles and places, full details with no alarms, guests or Harbour properties, a private event as busy, replacing and revoking a link, an unknown token, the rate limit and that only the hash is looked up.
package share_test

import (
	"context"
	"strings"
	"testing"

	"harbour/internal/calstore"
	"harbour/internal/testutil"
)

const feedEvent = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:feed-1@t\r\nDTSTAMP:20261101T000000Z\r\nDTSTART;TZID=Europe/Amsterdam:20261112T100000\r\nDTEND;TZID=Europe/Amsterdam:20261112T110000\r\nSUMMARY:Secret-Dentist\r\nLOCATION:Secret-Street 1\r\nDESCRIPTION:Secret-Notes\r\nATTENDEE:mailto:guest@example.org\r\nX-HARBOUR-FOR:abc\r\nBEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:Secret-Alarm\r\nTRIGGER:-PT15M\r\nEND:VALARM\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n|BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:feed-2@t\r\nDTSTAMP:20261101T000000Z\r\nDTSTART;TZID=Europe/Amsterdam:20261113T100000\r\nDTEND;TZID=Europe/Amsterdam:20261113T110000\r\nSUMMARY:Secret-Private\r\nCLASS:PRIVATE\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

type feedAnswer struct {
	Active  bool
	Level   string
	URL     string
	Fetches int
}

func (w *world) feedSetup() (calendar string) {
	w.t.Helper()
	calendar = w.calendarID("jelle", "personal")
	for i, text := range strings.Split(feedEvent, "|") {
		if _, err := w.store.Put(context.Background(), calendar, "feed-"+string(rune('1'+i))+".ics", []byte(text), calstore.PutOptions{Via: "api"}); err != nil {
			w.t.Fatal(err)
		}
	}
	return calendar
}

func (w *world) publish(who, calendar, level string) (feedAnswer, int) {
	w.t.Helper()
	var out feedAnswer
	code := w.as(who, "PUT", "/api/calendar/collections/"+calendar+"/feed", `{"level":"`+level+`"}`, &out)
	return out, code
}

func (w *world) fetchFeed(url, addr string) (int, string) {
	w.t.Helper()
	path := url[strings.Index(url, "/api/feed/"):]
	rec := w.req(testutil.Request{Method: "GET", URL: path, RemoteAddr: addr})
	return rec.Code, rec.Body.String()
}

func TestFeedFullDetailsServesTheCalendarWithoutASignIn(t *testing.T) {
	w := newWorld(t)
	cal := w.feedSetup()
	feed, code := w.publish("jelle", cal, "everything")
	if code != 201 || !feed.Active || !strings.HasPrefix(feed.URL, w.public+"/api/feed/") || !strings.HasSuffix(feed.URL, "/calendar.ics") {
		t.Fatalf("publish: %d %+v", code, feed)
	}
	status, body := w.fetchFeed(feed.URL, "203.0.113.1:1")
	if status != 200 || !strings.Contains(body, "BEGIN:VCALENDAR") {
		t.Fatalf("fetch: %d %s", status, body)
	}
	for _, want := range []string{"Secret-Dentist", "Secret-Street 1", "Secret-Notes"} {
		if !strings.Contains(body, want) {
			t.Errorf("full details lack %s:\n%s", want, body)
		}
	}
	for _, never := range []string{"Secret-Alarm", "VALARM", "guest@example.org", "X-HARBOUR", "Secret-Private"} {
		if strings.Contains(body, never) {
			t.Errorf("the feed carries %s:\n%s", never, body)
		}
	}
	if !strings.Contains(body, "DTSTART;TZID=Europe/Amsterdam:20261113T100000") {
		t.Errorf("the private event is not there as busy time:\n%s", body)
	}
	// The owner sees the link again, with the same address, and how often it was fetched.
	var again feedAnswer
	if code := w.as("jelle", "GET", "/api/calendar/collections/"+cal+"/feed", "", &again); code != 200 || again.URL != feed.URL || again.Fetches != 1 {
		t.Errorf("get: %d %+v", code, again)
	}
}

func TestFeedBusyOnlyHidesTitlesPlacesAndNotes(t *testing.T) {
	w := newWorld(t)
	cal := w.feedSetup()
	feed, _ := w.publish("jelle", cal, "busy")
	status, body := w.fetchFeed(feed.URL, "203.0.113.2:1")
	if status != 200 || !strings.Contains(body, "SUMMARY:Busy") || !strings.Contains(body, "DTSTART;TZID=Europe/Amsterdam:20261112T100000") {
		t.Fatalf("busy feed: %d\n%s", status, body)
	}
	for _, never := range []string{"Secret-", "guest@example.org", "VALARM"} {
		if strings.Contains(body, never) {
			t.Errorf("a busy feed carries %s:\n%s", never, body)
		}
	}
}

func TestFeedRevokedReplacedAndUnknownAreTheSame404(t *testing.T) {
	w := newWorld(t)
	cal := w.feedSetup()
	first, _ := w.publish("jelle", cal, "busy")
	second, code := w.publish("jelle", cal, "everything")
	if code != 201 || second.URL == first.URL {
		t.Fatalf("replace: %d %+v", code, second)
	}
	if status, _ := w.fetchFeed(first.URL, "203.0.113.3:1"); status != 404 {
		t.Errorf("the replaced link = %d, want 404", status)
	}
	if status, _ := w.fetchFeed(second.URL, "203.0.113.3:1"); status != 200 {
		t.Errorf("the new link = %d", status)
	}
	if code := w.as("jelle", "DELETE", "/api/calendar/collections/"+cal+"/feed", "", nil); code != 204 {
		t.Fatalf("revoke: %d", code)
	}
	status, body := w.fetchFeed(second.URL, "203.0.113.3:1")
	if status != 404 || strings.Contains(body, "Secret") {
		t.Errorf("a revoked link = %d %s", status, body)
	}
	var none feedAnswer
	if code := w.as("jelle", "GET", "/api/calendar/collections/"+cal+"/feed", "", &none); code != 200 || none.Active || none.URL != "" {
		t.Errorf("after revoke: %d %+v", code, none)
	}
	rec := w.req(testutil.Request{Method: "GET", URL: "/api/feed/no-such-token/calendar.ics", RemoteAddr: "203.0.113.3:1"})
	if rec.Code != 404 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("unknown token: %d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
}

func TestFeedWhoMayPublish(t *testing.T) {
	w := newWorld(t)
	cal := w.feedSetup()
	family := w.calendarID("", "family")
	if _, code := w.publish("mila", cal, "busy"); code != 403 && code != 404 {
		t.Errorf("someone else's calendar = %d", code)
	}
	if _, code := w.publish("nina", family, "busy"); code != 403 {
		t.Errorf("a kid publishing Family = %d, want 403", code)
	}
	if _, code := w.publish("nina", w.calendarID("nina", "personal"), "busy"); code != 201 {
		t.Errorf("a kid's own calendar = %d, want 201", code)
	}
	if _, code := w.publish("jelle", family, "everything"); code != 201 {
		t.Errorf("an adult publishing Family = %d, want 201", code)
	}
	if code := w.as("", "PUT", "/api/calendar/collections/"+cal+"/feed", `{"level":"busy"}`, nil); code != 401 {
		t.Errorf("nobody signed in = %d, want 401", code)
	}
	if _, code := w.publish("jelle", cal, "titles"); code != 400 {
		t.Errorf("an unknown level = %d, want 400", code)
	}
}

func TestFeedIsRateLimitedPerAddress(t *testing.T) {
	w := newWorld(t)
	feed, _ := w.publish("jelle", w.feedSetup(), "busy")
	for i := 0; i < 60; i++ {
		if status, _ := w.fetchFeed(feed.URL, "203.0.113.50:1"); status != 200 {
			t.Fatalf("request %d: %d", i+1, status)
		}
	}
	if status, _ := w.fetchFeed(feed.URL, "203.0.113.50:1"); status != 429 {
		t.Errorf("the 61st request = %d, want 429", status)
	}
	if status, _ := w.fetchFeed(feed.URL, "203.0.113.51:1"); status != 200 {
		t.Errorf("another address = %d", status)
	}
}

func TestFeedStoresOnlyTheHashAndASealedToken(t *testing.T) {
	w := newWorld(t)
	feed, _ := w.publish("jelle", w.feedSetup(), "busy")
	token := feed.URL[strings.Index(feed.URL, "/api/feed/")+len("/api/feed/") : strings.LastIndex(feed.URL, "/calendar.ics")]
	recs, err := w.srv.App.FindAllRecords("calendar_feeds")
	if err != nil || len(recs) != 1 {
		t.Fatalf("rows: %v %d", err, len(recs))
	}
	for _, field := range []string{"tokenHash", "tokenSealed"} {
		if strings.Contains(recs[0].GetString(field), token) || recs[0].GetString(field) == "" {
			t.Errorf("%s = %q holds the token or is empty", field, recs[0].GetString(field))
		}
	}
}
