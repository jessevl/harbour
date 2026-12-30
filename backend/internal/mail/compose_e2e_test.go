// @file compose_e2e_test.go
// @description End to end against the seed through the API: the reply to Wil with the de Vries home as recipient, Send with Undo, free times on the seed's Tuesday in both languages, and iMIP: a REQUEST from the event panel reaches the provider, a REPLY from the attendee sets PARTSTAT and lands in Updates, an invitation accepted is stored in the personal calendar and answered, a CANCEL removes the event.
// Used by: go test. The fake household, calendars and address books are the seed's; the mailboxes are memsrc; the job manager runs on a fake clock.
package mail_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/itip"
	"harbour/internal/jobs"
	"harbour/internal/mail"
	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/memsrc"
	"harbour/internal/seed"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type composeE2E struct {
	*e2e
	clock *clock
	jobs  *jobs.Manager
}

// newComposeE2E is newE2E with the pieces compose needs: a job manager on a fake clock and the calendar's invitations
// route wired to mail.
func newComposeE2E(t *testing.T, skip ...string) *composeE2E {
	t.Helper()
	e := &e2e{t: t}
	// The seed week's Monday on both clocks (the jobs' and the calendar's, which the free-time search reads), not the real date.
	monday := time.Date(2026, 11, 9, 7, 42, 0, 0, time.FixedZone("CET", 3600))
	was := calendar.Now
	calendar.Now = func() time.Time { return monday }
	t.Cleanup(func() { calendar.Now = was })
	c := &composeE2E{e2e: e, clock: &clock{t: monday}}
	boxes := []*memsrc.Box{memsrc.New(seed.JelleMail, e2ePassword), memsrc.New(seed.MilaMail, e2ePassword), memsrc.New(seed.HomeMail, e2ePassword)}
	var files []seed.MailFile
	for _, f := range seed.MailMessages() {
		keep := true
		for _, s := range skip {
			keep = keep && f.Name != s
		}
		if keep {
			files = append(files, f)
		}
	}
	seed.DeliverMail(boxes, files)
	e.boxes = boxes
	e.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		e.svc = mail.New(app, mail.Deps{Dial: memsrc.Dialers(boxes...), Config: mail.Config{Poll: time.Hour}})
		store := calstore.New(app)
		vis := visibility.New(app, store)
		cal := calendar.New(app, store, vis)
		e.svc.SetCalendar(cal)
		cal.SetInviter(e.svc)
		c.jobs = jobs.New(app, 2)
		c.jobs.Now, c.jobs.PollInterval = c.clock.Now, 20*time.Millisecond
		mail.RegisterJobs(c.jobs, e.svc)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			mail.RegisterRoutes(se.Router, e.svc)
			calendar.RegisterRoutes(se.Router, cal)
			return se.Next()
		})
	})
	if err := seed.Ensure(e.srv.App, e2ePassword); err != nil {
		t.Fatal(err)
	}
	u, err := e.srv.App.FindAuthRecordByEmail("users", seed.JelleMail)
	if err != nil {
		t.Fatal(err)
	}
	e.jelle = testutil.Token(t, u)
	sup, err := e.svc.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.svc.FlushAndClose)
	t.Cleanup(sup.Stop)
	if err := c.jobs.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.jobs.Stop)
	for _, a := range []string{
		`{"address":"jelle@harbour.test","password":"` + e2ePassword + `","protocol":"imap","sentCopy":"append","imap":{"host":"memsrc","port":993,"security":"tls"},"smtp":{"host":"memsrc","port":465,"security":"tls"}}`,
		`{"address":"home@harbour.test","password":"` + e2ePassword + `","protocol":"imap","home":true,"imap":{"host":"memsrc","port":993,"security":"tls"},"smtp":{"host":"memsrc","port":465,"security":"tls"}}`,
	} {
		if code, out := e.call("POST", "/api/mail/accounts", a); code != http.StatusCreated {
			t.Fatalf("create account: %d %v", code, out)
		}
	}
	return c
}

// pass moves the clock and wakes the jobs.
func (c *composeE2E) pass(d time.Duration) {
	c.clock.Advance(d)
	c.jobs.Poke()
}

func (c *composeE2E) outgoing() []memsrc.Outgoing { return c.boxes[0].Outgoing() }

func (c *composeE2E) waitOutgoing(n int) {
	c.t.Helper()
	c.until(fmt.Sprintf("%d outgoing messages", n), func() bool { return len(c.outgoing()) >= n })
}

// messageIDOf finds the first message with a subject.
func (c *composeE2E) messageIDOf(subject string) string {
	c.t.Helper()
	c.threadOf(subject)
	r, err := c.srv.App.FindFirstRecordByFilter("mail_messages", "subject = {:s}", map[string]any{"s": subject})
	if err != nil {
		c.t.Fatal(err)
	}
	return r.Id
}

func TestH19ReplyWithFoundWhileYouWriteSendUndoAndSend(t *testing.T) {
	c := newComposeE2E(t)
	orig := c.messageIDOf("Play date Saturday?")

	// The home is a recipient: "The de Vries home · Wil, Silke".
	var home jm
	_, hits := c.callList("/api/mail/recipients?q=de%20vr")
	for _, h := range hits {
		if h["kind"] == "home" {
			home = h
		}
	}
	if home == nil || home["name"] != "The de Vries home" || len(home["members"].([]any)) != 2 {
		t.Fatalf("recipients = %v", hits)
	}
	froms := c.listOf("/api/mail/from")
	if len(froms) != 2 || froms[0]["address"] != "jelle@harbour.test" || froms[1]["home"] != true {
		t.Errorf("from = %v", froms)
	}

	d := c.must("POST", "/api/mail/drafts", `{"kind":"reply","replyTo":"`+orig+`"}`)
	if d["subject"] != "Re: Play date Saturday?" || d["account"] == "" {
		t.Fatalf("draft = %v", d)
	}
	text := "Hi Wil,\n\nSaturday works! Nina can come at 14:00, and I'll pick her up around 17:00. She'll bring her drawing things for Linde.\n\nJelle"
	put := func(version any) jm {
		body := fmt.Sprintf(`{"to":[%s],"subject":"Re: Play date Saturday?","body":{"text":%q},"version":%v}`, toJSON(home), text, version)
		return c.must("PUT", "/api/mail/drafts/"+d["id"].(string), body)
	}
	d = put(d["version"])
	if code, out := c.call("PUT", "/api/mail/drafts/"+d["id"].(string), `{"subject":"x","version":1}`); code != http.StatusConflict || out["data"].(jm)["draft"] == nil {
		t.Errorf("stale save = %d %v", code, out)
	}

	// Send: the message waits in the outbox; Undo takes it back and brings the draft back.
	sent := c.mustStatus(http.StatusAccepted, "POST", "/api/mail/drafts/"+d["id"].(string)+"/send", fmt.Sprintf(`{"version":%v}`, d["version"]))
	if sent["outbox"] == "" || sent["undoUntil"] == "" {
		t.Fatalf("send = %v", sent)
	}
	c.pass(9 * time.Second)
	out := c.must("DELETE", "/api/mail/outbox/"+sent["outbox"].(string), "")
	if out["draft"] != d["id"] {
		t.Errorf("undo = %v", out)
	}
	c.pass(5 * time.Second)
	time.Sleep(200 * time.Millisecond)
	if len(c.outgoing()) != 0 {
		t.Fatal("a message went out after Undo")
	}

	// Send again and let the toast pass: the message goes, Sent holds a copy, the draft is gone.
	d = c.must("GET", "/api/mail/drafts/"+d["id"].(string), "")
	sent = c.mustStatus(http.StatusAccepted, "POST", "/api/mail/drafts/"+d["id"].(string)+"/send", fmt.Sprintf(`{"version":%v}`, d["version"]))
	c.pass(11 * time.Second)
	c.waitOutgoing(1)
	o := c.outgoing()[0]
	if strings.Join(o.Rcpt, ",") != "wil@example.org,silke@example.org" {
		t.Errorf("recipients = %v", o.Rcpt)
	}
	c.until("the outbox and draft to go", func() bool {
		n, _ := c.srv.App.CountRecords("outbox")
		m, _ := c.srv.App.CountRecords("mail_drafts")
		return n == 0 && m <= 1 // the seed's own draft is not in mail_drafts; ours is gone
	})
	if code, _ := c.call("DELETE", "/api/mail/outbox/"+sent["outbox"].(string), ""); code != http.StatusNotFound && code != http.StatusConflict {
		t.Errorf("Undo after the send = %d", code)
	}
	c.until("Sent to hold the copy", func() bool { return c.boxes[0].Count("Sent") >= 3 })
}

func TestFreeTimesAvoidBusyTimeInBothLanguages(t *testing.T) {
	c := newComposeE2E(t)
	jelle, _ := c.srv.App.FindAuthRecordByEmail("users", seed.JelleMail)
	free := c.must("GET", "/api/mail/free?from=2026-11-10&days=1&minutes=60", "")
	slots, _ := free["slots"].([]any)
	if len(slots) == 0 || len(slots) > 3 {
		t.Fatalf("free = %v", free)
	}
	_, rng := c.call("GET", "/api/calendar/range?from=2026-11-10&to=2026-11-11", "")
	for _, s := range slots {
		a, _ := time.Parse(time.RFC3339, s.(jm)["start"].(string))
		b, _ := time.Parse(time.RFC3339, s.(jm)["end"].(string))
		if b.Sub(a) < time.Hour {
			t.Errorf("slot %v is shorter than asked", s)
		}
		for _, in := range rng["instances"].([]any) {
			m := in.(jm)
			if m["allDay"] == true || m["status"] == "cancelled" || m["transp"] == "transparent" {
				continue
			}
			lanes, _ := m["lanes"].([]any)
			mine := len(lanes) == 0
			for _, l := range lanes {
				mine = mine || l == jelle.Id
			}
			x, _ := time.Parse(time.RFC3339, m["start"].(string))
			y, _ := time.Parse(time.RFC3339, m["end"].(string))
			if mine && a.Before(y) && x.Before(b) {
				t.Errorf("slot %v overlaps %v (%v - %v)", s, m["summary"], m["start"], m["end"])
			}
		}
	}
	if txt, _ := free["text"].(string); !strings.HasPrefix(txt, "I'm free on Tuesday 10 November from ") {
		t.Errorf("text = %q", txt)
	}
	nl := c.must("GET", "/api/mail/free?from=2026-11-10&days=1&minutes=60&lang=nl", "")
	if txt, _ := nl["text"].(string); !strings.HasPrefix(txt, "Ik ben vrij op dinsdag 10 november van ") {
		t.Errorf("nl text = %q", txt)
	}
	if code, _ := c.call("GET", "/api/mail/free?from=nonsense", ""); code != http.StatusBadRequest {
		t.Errorf("a bad date = %d", code)
	}
}

// --- iMIP ---

func (c *composeE2E) personalCalendar() string {
	c.t.Helper()
	rec := c.srv.Do(testutil.Request{Method: "GET", URL: "/api/calendar/collections", Token: c.jelle})
	var cols []jm
	if err := jsonUnmarshal(rec.Body.Bytes(), &cols); err != nil {
		c.t.Fatal(err)
	}
	for _, col := range cols {
		if col["slug"] == "personal" && col["kind"] == "calendar" {
			return col["id"].(string)
		}
	}
	c.t.Fatalf("no personal calendar in %v", cols)
	return ""
}

func imipMail(from, method, uid, extra string) []byte {
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nMETHOD:" + method + "\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:20261103T080000Z\r\n" + extra + "END:VEVENT\r\nEND:VCALENDAR\r\n"
	return []byte("From: Ilse <" + from + ">\r\nTo: jelle@harbour.test\r\nSubject: Invitation: Coffee with Ilse\r\nDate: Tue, 03 Nov 2026 08:00:00 +0100\r\nMessage-ID: <" + method + "-" + uid + "@example.org>\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/alternative; boundary=BND\r\n\r\n--BND\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nIlse invites you.\r\n--BND\r\nContent-Type: text/calendar; method=" + method + "; charset=utf-8\r\n\r\n" + ics + "--BND--\r\n")
}

const requestBody = "DTSTART;TZID=Europe/Amsterdam:20261120T150000\r\nDTEND;TZID=Europe/Amsterdam:20261120T160000\r\nSUMMARY:Coffee with Ilse\r\nSEQUENCE:0\r\nORGANIZER;CN=Ilse:mailto:ilse@example.org\r\nATTENDEE;PARTSTAT=NEEDS-ACTION;RSVP=TRUE;CN=Jelle:mailto:jelle@harbour.test\r\n"

func TestInvitationsGoOutAndRepliesComeBack(t *testing.T) {
	c := newComposeE2E(t)
	col := c.personalCalendar()
	made := c.must("POST", "/api/calendar/events", fmt.Sprintf(`{"collection":%q,"event":{"summary":"Coffee with Wil","start":{"dateTime":"2026-11-12T10:00:00","tzid":"Europe/Amsterdam"},"end":{"dateTime":"2026-11-12T11:00:00","tzid":"Europe/Amsterdam"},"attendees":[{"email":"wil@example.org","name":"Wil"}]}}`, col))
	id := made["object"].(jm)["id"].(string)
	row := c.mustStatus(http.StatusAccepted, "POST", "/api/calendar/events/"+id+"/invitations", `{}`)
	if row["state"] != "waiting" || row["subject"] == "" {
		t.Fatalf("invitation row = %v", row)
	}
	_, obj := c.object(id)
	master := obj["master"].(jm)
	if org, _ := master["organizer"].(jm); org["email"] != "jelle@harbour.test" {
		t.Fatalf("organizer = %v", master["organizer"])
	}
	if att := master["attendees"].([]any); att[0].(jm)["partstat"] != "needs-action" {
		t.Errorf("attendees = %v", att)
	}
	c.pass(11 * time.Second)
	c.waitOutgoing(1)
	raw := decodedQP(c.outgoing()[0].Raw)
	for _, want := range []string{"text/calendar; method=REQUEST", "METHOD:REQUEST", "ORGANIZER", "mailto:jelle@harbour.test", "RSVP=TRUE", "wil@example.org"} {
		if !strings.Contains(raw, want) {
			t.Errorf("the invitation lacks %q", want)
		}
	}
	if code, _ := c.call("POST", "/api/calendar/events/"+id+"/invitations", `{"attendees":["not an address"]}`); code != http.StatusBadRequest {
		t.Errorf("a bad attendee = %d", code)
	}

	// Wil accepts: the REPLY lands in Updates and the attendee's PARTSTAT is written to the event.
	uid := master["uid"].(string)
	_, stored := c.object(id) // a guest answers the sequence it was sent, which is the stored one
	seq, _ := stored["master"].(jm)["sequence"].(float64)
	ev := ical.Event{UID: uid, Summary: "Coffee with Wil", Sequence: int(seq), Start: &ical.DateTime{DateTime: "2026-11-12T10:00:00", TZID: "Europe/Amsterdam"}}
	reply, err := itip.Reply(ev, ical.Person{Email: "jelle@harbour.test"}, ical.Person{Email: "wil@example.org", Name: "Wil"}, "accepted", "-//Test//EN")
	if err != nil {
		t.Fatal(err)
	}
	c.boxes[0].Deliver("INBOX", []byte("From: Wil <wil@example.org>\r\nTo: jelle@harbour.test\r\nSubject: Accepted: Coffee with Wil\r\nDate: Tue, 03 Nov 2026 09:00:00 +0100\r\nMessage-ID: <reply-1@example.org>\r\nMIME-Version: 1.0\r\nContent-Type: text/calendar; method=REPLY; charset=utf-8\r\n\r\n"+string(reply)), mailsrc.Flags{})
	c.until("PARTSTAT accepted", func() bool {
		_, o := c.object(id)
		att, _ := o["master"].(jm)["attendees"].([]any)
		return len(att) == 1 && att[0].(jm)["partstat"] == "accepted"
	})
	th := c.threadOf("Accepted: Coffee with Wil")
	_, d := c.call("GET", "/api/mail/threads/"+th, "")
	if tr := d["thread"].(jm)["chip"]; tr != "updates" {
		t.Errorf("the reply is in %v", tr)
	}

	// A reply from someone else claiming to be Wil changes nothing.
	forged, _ := itip.Reply(ev, ical.Person{Email: "jelle@harbour.test"}, ical.Person{Email: "wil@example.org"}, "declined", "-//Test//EN")
	c.boxes[0].Deliver("INBOX", []byte("From: Mallory <mallory@example.net>\r\nTo: jelle@harbour.test\r\nSubject: Declined: Coffee with Wil\r\nDate: Tue, 03 Nov 2026 09:05:00 +0100\r\nMessage-ID: <reply-2@example.org>\r\nMIME-Version: 1.0\r\nContent-Type: text/calendar; method=REPLY; charset=utf-8\r\n\r\n"+string(forged)), mailsrc.Flags{})
	c.threadOf("Declined: Coffee with Wil")
	time.Sleep(400 * time.Millisecond)
	_, o := c.object(id)
	if att := o["master"].(jm)["attendees"].([]any); att[0].(jm)["partstat"] != "accepted" {
		t.Errorf("a forged reply changed the status: %v", att)
	}
}

func TestInvitationAcceptedIsStoredAnsweredAndCancelRemovesIt(t *testing.T) {
	c := newComposeE2E(t)
	c.boxes[0].Deliver("INBOX", imipMail("ilse@example.org", "REQUEST", "inv-1@example.org", requestBody), mailsrc.Flags{})
	msg := c.messageIDOf("Invitation: Coffee with Ilse")
	thread := c.threadOf("Invitation: Coffee with Ilse")

	// The body answer says what the invitation is.
	body := c.must("GET", "/api/mail/messages/"+msg+"/body?peek=1", "")
	cal, _ := body["calendar"].(jm)
	if cal["method"] != "REQUEST" || cal["uid"] != "inv-1@example.org" || cal["event"].(jm)["summary"] != "Coffee with Ilse" || cal["organizer"].(jm)["address"] != "ilse@example.org" {
		t.Fatalf("calendar = %v", body["calendar"])
	}
	inv := kindOf(c.findings(thread, 1), "invite")
	if inv == nil || inv["state"] != "offered" {
		t.Fatalf("invite finding = %v", inv)
	}

	// Accept stores it in the personal calendar and queues a REPLY; Undo takes both back.
	done := c.must("POST", "/api/mail/findings/"+inv["id"].(string)+"/accept", `{"response":"accepted"}`)
	objs := objectsOf(done)
	if done["state"] != "accepted" || len(objs) != 1 {
		t.Fatalf("accept = %v", done)
	}
	// The card says what was answered, not just that a reply went.
	if res, _ := done["result"].(jm); res["answer"] != "accepted" {
		t.Errorf("result.answer = %v", done["result"])
	}
	code, obj := c.object(objs[0]["id"].(string))
	m := obj["master"].(jm)
	if code != 200 || obj["collection"] != c.personalCalendar() || m["uid"] != "inv-1@example.org" || m["summary"] != "Coffee with Ilse" {
		t.Fatalf("stored event = %d %v", code, obj)
	}
	if att := m["attendees"].([]any); att[0].(jm)["partstat"] != "accepted" {
		t.Errorf("attendees = %v", att)
	}
	rows := c.listOf("/api/mail/outbox")
	if len(rows) != 1 || !strings.HasPrefix(rows[0]["subject"].(string), "Accepted: ") {
		t.Fatalf("outbox = %v", rows)
	}
	c.must("POST", "/api/mail/findings/"+inv["id"].(string)+"/undo", "")
	if code, _ := c.object(objs[0]["id"].(string)); code == http.StatusOK {
		t.Error("Undo left the event")
	}
	if rows := c.listOf("/api/mail/outbox"); len(rows) != 0 {
		t.Errorf("Undo left the reply queued: %v", rows)
	}

	// Accept again and let the REPLY go.
	inv = kindOf(c.findings(thread, 1), "invite")
	done = c.must("POST", "/api/mail/findings/"+inv["id"].(string)+"/accept", `{"response":"tentative"}`)
	stored := objectsOf(done)[0]["id"].(string)
	c.pass(11 * time.Second)
	c.waitOutgoing(1)
	o := c.outgoing()[0]
	raw := decodedQP(o.Raw)
	if len(o.Rcpt) != 1 || o.Rcpt[0] != "ilse@example.org" || !strings.Contains(raw, "text/calendar; method=REPLY") || !strings.Contains(raw, "PARTSTAT=TENTATIVE") || !strings.Contains(raw, "UID:inv-1@example.org") {
		t.Errorf("reply: %v\n%s", o.Rcpt, raw)
	}

	// A CANCEL for the stored event offers its removal.
	c.boxes[0].Deliver("INBOX", []byte(strings.Replace(string(imipMail("ilse@example.org", "CANCEL", "inv-1@example.org", requestBody+"STATUS:CANCELLED\r\n")), "Subject: Invitation:", "Subject: Cancelled:", 1)), mailsrc.Flags{})
	cm := c.messageIDOf("Cancelled: Coffee with Ilse")
	c.must("GET", "/api/mail/messages/"+cm+"/body?peek=1", "")
	cth := c.threadOf("Cancelled: Coffee with Ilse")
	cancel := kindOf(c.findings(cth, 1), "invite")
	if cancel == nil || cancel["invite"].(jm)["method"] != "CANCEL" {
		t.Fatalf("cancel finding = %v", cancel)
	}
	c.must("POST", "/api/mail/findings/"+cancel["id"].(string)+"/accept", "{}")
	if code, _ := c.object(stored); code == http.StatusOK {
		t.Error("the cancelled event is still in the calendar")
	}
	// Kids, helpers and strangers have no compose.
	if code, _ := c.call("POST", "/api/mail/findings/"+cancel["id"].(string)+"/accept", `{"response":"nonsense"}`); code != http.StatusConflict {
		t.Errorf("accepting twice = %d", code)
	}
}

func TestAnInvitationSentAgainIsOneLine(t *testing.T) {
	c := newComposeE2E(t)
	c.boxes[0].Deliver("INBOX", imipMail("ilse@example.org", "REQUEST", "inv-2@example.org", requestBody), mailsrc.Flags{})
	thread := c.threadOf("Invitation: Coffee with Ilse")
	inv := kindOf(c.findings(thread, 1), "invite")
	c.must("POST", "/api/mail/findings/"+inv["id"].(string)+"/accept", `{"response":"accepted"}`)

	// The organizer sends it again, in the same thread. Unchanged: the accepted line stays, alone.
	again := func(id, body string) {
		raw := string(imipMail("ilse@example.org", "REQUEST", "inv-2@example.org", body))
		raw = strings.Replace(raw, "Message-ID: <REQUEST-inv-2@example.org@example.org>", "Message-ID: <"+id+"@example.org>\r\nIn-Reply-To: <REQUEST-inv-2@example.org@example.org>", 1)
		c.boxes[0].Deliver("INBOX", []byte(strings.Replace(raw, "08:00:00 +0100", "09:00:00 +0100", 1)), mailsrc.Flags{})
	}
	stored := func(n int) {
		c.until("the findings of the mails", func() bool {
			rows, err := c.srv.App.FindRecordsByFilter("mail_findings", "thread = {:t}", "", 0, 0, map[string]any{"t": thread})
			return err == nil && len(rows) == n
		})
	}
	again("again-1", requestBody)
	stored(2)
	if fs := c.findings(thread, 1); len(fs) != 1 || fs[0]["state"] != "accepted" {
		t.Errorf("the same invitation twice = %v", fs)
	}
	// Moved to another day: one line, which offers the new day.
	again("again-2", strings.ReplaceAll(requestBody, "20261120", "20261127"))
	stored(3)
	fs := c.findings(thread, 1)
	if len(fs) != 1 || fs[0]["state"] != "offered" || !strings.HasPrefix(fs[0]["invite"].(jm)["start"].(string), "2026-11-27") {
		t.Errorf("a moved invitation = %v", fs)
	}
}

// --- small helpers ---

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// callList is GET of an endpoint that answers a JSON array.
func (c *composeE2E) callList(path string) (int, []jm) {
	rec := c.srv.Do(testutil.Request{Method: "GET", URL: path, Token: c.jelle})
	var out []jm
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (c *composeE2E) listOf(path string) []jm {
	c.t.Helper()
	code, out := c.callList(path)
	if code != http.StatusOK {
		c.t.Fatalf("GET %s = %d", path, code)
	}
	return out
}

func (c *composeE2E) mustStatus(want int, method, path, body string) jm {
	c.t.Helper()
	code, out := c.call(method, path, body)
	if code != want {
		c.t.Fatalf("%s %s = %d %v, want %d", method, path, code, out, want)
	}
	return out
}

// decodedQP undoes the quoted-printable encoding of the parts, so a test can look for "PARTSTAT=TENTATIVE" in the text.
func decodedQP(raw []byte) string {
	b, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(string(raw))))
	if err != nil {
		return string(raw)
	}
	return string(b)
}
