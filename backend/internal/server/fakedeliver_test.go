// @file fakedeliver_test.go
// @description Tests the fake mail routes: delivery of plain, HTML and iMIP messages, the outbox listing, and that neither route exists without HARBOUR_FAKE=1.
// Used by: go test.
package server

import (
	"net/http"
	"strings"
	"testing"

	"harbour/internal/config"
	"harbour/internal/testutil"
)

func TestFakeMailRoutesExistOnlyInFakeMode(t *testing.T) {
	const pw = "harbour-dev-only"
	s := newTestServer(t, config.Config{Fake: true, FakePassword: pw})
	jelle := signIn(t, s, "jelle@harbour.test", pw)
	if code, _, body := jsonCall(s, "POST", "/api/fake/mail/deliver", jelle, `{"to":"jelle@harbour.test","from":"x@news.example","subject":"Hi","body":"b","html":"<p>b</p>","ics":"BEGIN:VCALENDAR\nEND:VCALENDAR","method":"request"}`); code != 204 {
		t.Fatalf("deliver = %d %s", code, body)
	}
	// folder "Sent" files a message the mailbox's owner sent; the mailbox is the sender.
	if code, _, body := jsonCall(s, "POST", "/api/fake/mail/deliver", jelle, `{"to":"koos@bakker.example","from":"jelle@harbour.test","subject":"Hello","body":"b","folder":"Sent"}`); code != 204 {
		t.Fatalf("deliver to Sent = %d %s", code, body)
	}
	if code, _, _ := jsonCall(s, "POST", "/api/fake/mail/deliver", jelle, `{"to":"jelle@harbour.test","from":"nobody@harbour.test","folder":"Sent"}`); code != 404 {
		t.Errorf("Sent of an unknown mailbox = %d", code)
	}
	if code, _, _ := jsonCall(s, "POST", "/api/fake/mail/deliver", jelle, `{"to":"nobody@harbour.test","from":"x@news.example"}`); code != 404 {
		t.Errorf("unknown mailbox = %d", code)
	}
	if rec := s.Get("/api/fake/mail/outbox", jelle); rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), "[") {
		t.Errorf("outbox = %d %s", rec.Code, rec.Body)
	}

	real := newTestServer(t, config.Config{})
	for _, r := range [][2]string{{http.MethodPost, "/api/fake/mail/deliver"}, {http.MethodGet, "/api/fake/mail/outbox"}} {
		if rec := real.Do(testutil.Request{Method: r[0], URL: r[1], Body: `{}`}); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s outside fake mode = %d, want 404", r[0], r[1], rec.Code)
		}
	}
}

func TestBuildFakeMessageParts(t *testing.T) {
	raw := buildFakeMessage(fakeDelivery{To: "a@b.test", From: "c@d.test", Subject: "S", Body: "t", HTML: "<p>h</p>", ICS: "BEGIN:VCALENDAR\nEND:VCALENDAR", Method: "request"}, "id@x")
	for _, want := range []string{"multipart/alternative", "text/html", "text/calendar; charset=utf-8; method=REQUEST", "BEGIN:VCALENDAR\r\nEND:VCALENDAR"} {
		if !strings.Contains(raw, want) {
			t.Errorf("message lacks %q", want)
		}
	}
}
