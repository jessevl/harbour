// @file imip_notify_test.go
// @description Guests of an event, through the calendar API and the fake mail provider: adding a guest on save sends a REQUEST from the organizer's account, his Accept by mail shows on the event, moving the event sends an update, removing him sends a CANCEL, a reply from a non-guest changes nothing, and deleting the event cancels it for the rest.
// Used by: go test.
package mail_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"harbour/internal/calstore/ical"
	"harbour/internal/itip"
	"harbour/internal/mailsrc"
	"harbour/internal/testutil"
)

func (c *composeE2E) sent(n int) []string {
	c.t.Helper()
	c.pass(11 * time.Second) // the undo window of an invitation
	c.waitOutgoing(n)
	var out []string
	for _, o := range c.outgoing() {
		out = append(out, decodedQP(o.Raw))
	}
	return out
}

func guestState(att []any, email string) string {
	for _, a := range att {
		if m := a.(jm); m["email"] == email {
			s, _ := m["partstat"].(string)
			return s
		}
	}
	return "gone"
}

func TestGuestsAreInvitedUpdatedAnsweredAndCancelled(t *testing.T) {
	c := newComposeE2E(t)
	col := c.personalCalendar()
	made := c.must("POST", "/api/calendar/events", fmt.Sprintf(`{"collection":%q,"event":{"summary":"Dinner","start":{"dateTime":"2026-11-14T18:00:00","tzid":"Europe/Amsterdam"},"end":{"dateTime":"2026-11-14T20:00:00","tzid":"Europe/Amsterdam"}}}`, col))
	obj := made["object"].(jm)
	id, uid := obj["id"].(string), obj["master"].(jm)["uid"].(string)
	if n := len(c.outgoing()); n != 0 {
		t.Fatalf("an event without guests sent %d mails", n)
	}

	// Inviting koos@example.org on save sends a REQUEST from Jelle's account.
	_, o := c.object(id)
	master := o["master"].(jm)
	c.must("PATCH", "/api/calendar/events/"+id, `{"scope":"series","changes":{"attendees":{"from":null,"to":[{"email":"koos@example.org","name":"Koos"}]}}}`)
	raw := c.sent(1)[0]
	for _, want := range []string{"text/calendar; method=REQUEST", "METHOD:REQUEST", "mailto:jelle@harbour.test", "koos@example.org", "invites you to Dinner"} {
		if !strings.Contains(raw, want) {
			t.Errorf("the invitation lacks %q", want)
		}
	}
	if from := c.outgoing()[0].From; !strings.Contains(from, "jelle@harbour.test") {
		t.Errorf("sent from %q", from)
	}
	_, o = c.object(id)
	if got := guestState(o["master"].(jm)["attendees"].([]any), "koos@example.org"); got != "needs-action" {
		t.Fatalf("koos = %q", got)
	}
	_ = master

	// His Accept by mail shows on the event.
	ev := ical.Event{UID: uid, Summary: "Dinner", Start: &ical.DateTime{DateTime: "2026-11-14T18:00:00", TZID: "Europe/Amsterdam"}}
	reply := func(from, who, partstat, mid string) {
		ics, err := itip.Reply(ev, ical.Person{Email: "jelle@harbour.test"}, ical.Person{Email: who}, partstat, "-//Test//EN")
		if err != nil {
			t.Fatal(err)
		}
		c.boxes[0].Deliver("INBOX", []byte("From: "+from+"\r\nTo: jelle@harbour.test\r\nSubject: Re: Dinner "+mid+"\r\nDate: Tue, 03 Nov 2026 09:00:00 +0100\r\nMessage-ID: <"+mid+"@example.org>\r\nMIME-Version: 1.0\r\nContent-Type: text/calendar; method=REPLY; charset=utf-8\r\n\r\n"+string(ics)), mailsrc.Flags{})
	}
	reply("Koos <koos@example.org>", "koos@example.org", "accepted", "r1")
	c.until("koos accepted", func() bool {
		_, o := c.object(id)
		return guestState(o["master"].(jm)["attendees"].([]any), "koos@example.org") == "accepted"
	})

	// A reply from someone who is not a guest changes nothing.
	reply("Mallory <mallory@example.net>", "mallory@example.net", "declined", "r2")
	c.threadOf("Re: Dinner r2")
	time.Sleep(300 * time.Millisecond)
	_, o = c.object(id)
	att := o["master"].(jm)["attendees"].([]any)
	if len(att) != 1 || guestState(att, "koos@example.org") != "accepted" {
		t.Fatalf("a stranger's reply changed the guests: %v", att)
	}

	// Moving the event sends an update, with a higher sequence.
	etag := o["etag"].(string)
	_ = etag
	c.must("PATCH", "/api/calendar/events/"+id, `{"scope":"series","changes":{"start":{"from":{"dateTime":"2026-11-14T18:00:00","tzid":"Europe/Amsterdam"},"to":{"dateTime":"2026-11-14T19:00:00","tzid":"Europe/Amsterdam"}},"end":{"from":{"dateTime":"2026-11-14T20:00:00","tzid":"Europe/Amsterdam"},"to":{"dateTime":"2026-11-14T21:00:00","tzid":"Europe/Amsterdam"}}}}`)
	time.Sleep(300 * time.Millisecond)
	if n := len(c.outgoing()); n != 1 {
		t.Fatalf("saving a change sent %d mails, want none until the client asks", n)
	}
	c.update(id)
	upd := c.sent(2)[1]
	for _, want := range []string{"METHOD:REQUEST", "koos@example.org", "DTSTART;TZID=Europe/Amsterdam:20261114T190000", "Updated invitation: Dinner"} {
		if !strings.Contains(upd, want) {
			t.Errorf("the update lacks %q", want)
		}
	}
	if !strings.Contains(upd, "SEQUENCE:1") && !strings.Contains(upd, "SEQUENCE:2") {
		t.Errorf("the update does not raise the sequence: %s", upd)
	}

	// A change that is not to the time (the title) is sent with a higher sequence again, and the stored text carries it.
	seqOf := func(text string) string {
		i := strings.Index(text, "SEQUENCE:")
		if i < 0 {
			return ""
		}
		return strings.TrimSpace(strings.SplitN(text[i+len("SEQUENCE:"):], "\r\n", 2)[0])
	}
	c.must("PATCH", "/api/calendar/events/"+id, `{"scope":"series","changes":{"summary":{"from":"Dinner","to":"Dinner at eight"}}}`)
	c.update(id)
	again := c.sent(3)[2]
	if seqOf(again) == "" || seqOf(again) == seqOf(upd) {
		t.Errorf("a second update repeats the sequence: %q after %q", seqOf(again), seqOf(upd))
	}
	if _, o = c.object(id); fmt.Sprint(o["master"].(jm)["sequence"]) != seqOf(again) {
		t.Errorf("the stored SEQUENCE %v is not the one sent, %q", o["master"].(jm)["sequence"], seqOf(again))
	}

	// A second guest, then removing the first sends him a CANCEL and the other nothing of it.
	c.must("PATCH", "/api/calendar/events/"+id, `{"scope":"series","changes":{"attendees":{"from":null,"to":[{"email":"koos@example.org","name":"Koos","partstat":"accepted"},{"email":"anna@example.org"}]}}}`)
	c.sent(4)
	c.must("PATCH", "/api/calendar/events/"+id, `{"scope":"series","changes":{"attendees":{"from":null,"to":[{"email":"anna@example.org"}]}}}`)
	cancelled := c.sent(5)[4]
	if !strings.Contains(cancelled, "METHOD:CANCEL") || !strings.Contains(cancelled, "koos@example.org") || strings.Contains(cancelled, "anna@example.org") {
		t.Errorf("removing a guest: %s", cancelled)
	}

	// Deleting the event cancels it for the guests left.
	c.mustDelete(id)
	last := c.sent(6)[5]
	if !strings.Contains(last, "METHOD:CANCEL") || !strings.Contains(last, "anna@example.org") {
		t.Errorf("deleting: %s", last)
	}
}

func (c *composeE2E) mustDelete(id string) {
	c.t.Helper()
	rec := c.srv.Do(testutil.Request{Method: "DELETE", URL: "/api/calendar/events/" + id + "?scope=series", Token: c.jelle, Headers: map[string]string{"If-Match": "*"}})
	if rec.Code != 204 {
		c.t.Fatalf("DELETE = %d", rec.Code)
	}
}

// update asks for the "Updated invitation" mail the person agreed to send (202 from the invitations route).
func (c *e2e) update(id string) {
	c.t.Helper()
	if code, out := c.call("POST", "/api/calendar/events/"+id+"/invitations", `{"attendees":["koos@example.org"],"update":true}`); code != http.StatusAccepted {
		c.t.Fatalf("send the update = %d %v", code, out)
	}
}
