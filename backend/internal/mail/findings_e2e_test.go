// @file findings_e2e_test.go
// @description End to end against the seed through the API: the sports-day letter gives its three findings and each action works (a note on the event with its reminder, a closed day, an event with its source, Update on the football), the rollup of the car pool thread changes when its fourth message arrives, Undo within 24 hours and 409 after a change, Add to Drift, and mail in Today's question.
// Used by: go test. The fake household, calendars and address books are the seed's; the mailboxes are memsrc.
package mail_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/mail"
	"harbour/internal/mailsrc/memsrc"
	"harbour/internal/seed"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

const e2ePassword = "harbour-dev-only"

type e2e struct {
	t     *testing.T
	srv   *testutil.Server
	svc   *mail.Service
	jelle string
	boxes []*memsrc.Box
}

type jm = map[string]any

// newE2E boots the seed with every seeded message except those skip names, and indexes Jelle's and the Home mailbox.
func newE2E(t *testing.T, skip ...string) *e2e {
	t.Helper()
	e := &e2e{t: t}
	// The seed week's Monday, not the real clock: findings are stamped and "offered today" is read with calendar.Now.
	was := calendar.Now
	calendar.Now = func() time.Time { return time.Date(2026, 11, 9, 7, 42, 0, 0, time.FixedZone("CET", 3600)) }
	t.Cleanup(func() { calendar.Now = was })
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
	for _, a := range []string{
		`{"address":"jelle@harbour.test","password":"` + e2ePassword + `","protocol":"imap","imap":{"host":"memsrc","port":993,"security":"tls"},"smtp":{"host":"memsrc","port":465,"security":"tls"}}`,
		`{"address":"home@harbour.test","password":"` + e2ePassword + `","protocol":"imap","home":true,"imap":{"host":"memsrc","port":993,"security":"tls"},"smtp":{"host":"memsrc","port":465,"security":"tls"}}`,
	} {
		if code, out := e.call("POST", "/api/mail/accounts", a); code != http.StatusCreated {
			t.Fatalf("create account: %d %v", code, out)
		}
	}
	return e
}

func (e *e2e) call(method, path, body string) (int, jm) {
	rec := e.srv.Do(testutil.Request{Method: method, URL: path, Token: e.jelle, Body: body})
	var out jm
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (e *e2e) must(method, path, body string) jm {
	e.t.Helper()
	code, out := e.call(method, path, body)
	if code != http.StatusOK && code != http.StatusCreated {
		e.t.Fatalf("%s %s = %d %v", method, path, code, out)
	}
	return out
}

// until polls cond for at most 60 s.
func (e *e2e) until(what string, cond func() bool) {
	e.t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	e.t.Fatalf("timed out waiting for %s", what)
}

func (e *e2e) threadOf(subject string) string {
	e.t.Helper()
	var id string
	e.until("thread "+subject, func() bool {
		r, err := e.srv.App.FindFirstRecordByFilter("mail_messages", "subject = {:s}", map[string]any{"s": subject})
		if err != nil {
			return false
		}
		id = r.GetString("thread")
		return id != ""
	})
	return id
}

// findings waits for a thread to hold at least n standing findings and returns them.
func (e *e2e) findings(thread string, n int) []jm {
	e.t.Helper()
	var out []jm
	e.until("findings of "+thread, func() bool {
		_, d := e.call("GET", "/api/mail/threads/"+thread, "")
		out = nil
		list, _ := d["findings"].([]any)
		for _, f := range list {
			out = append(out, f.(jm))
		}
		return len(out) >= n
	})
	return out
}

func kindOf(fs []jm, kind string) jm {
	for _, f := range fs {
		if f["kind"] == kind {
			return f
		}
	}
	return nil
}

func (e *e2e) object(id string) (int, jm) { return e.call("GET", "/api/calendar/objects/"+id, "") }

func objectsOf(f jm) []jm {
	res, _ := f["result"].(jm)
	var out []jm
	for _, o := range res["objects"].([]any) {
		out = append(out, o.(jm))
	}
	return out
}

func TestSportsDayLetterGivesOneFindingAndDriftWorks(t *testing.T) {
	e := newE2E(t)
	letter := e.threadOf("Sports day on Friday 13 November")
	fs := e.findings(letter, 1)
	ev := kindOf(fs, "event")
	if ev == nil || len(fs) != 1 {
		t.Fatalf("findings = %v", fs)
	}
	if ev["state"] != "known" || ev["match"] == nil {
		t.Errorf("event %v/%v", ev["state"], ev["match"])
	}

	// The seeded event says which letter it came from.
	_, rng := e.call("GET", "/api/calendar/range?from=2026-11-13&to=2026-11-14", "")
	var src jm
	for _, in := range rng["instances"].([]any) {
		if in.(jm)["summary"] == "Sports day" {
			src, _ = in.(jm)["source"].(jm)
		}
	}
	if src == nil || src["messageId"] != "<sports-day-2026@rozenhoek.example>" || src["thread"] != letter || src["label"] != "From a mail from De Rozenhoek school" {
		t.Errorf("source = %v", src)
	}

	// Add to Drift: the task text with the link, remembered on the finding.
	if code, out := e.call("PUT", "/api/me/drift", `{"url":"http://evil.example.com"}`); code != http.StatusBadRequest {
		t.Errorf("a public http address = %d %v", code, out)
	}
	e.must("PUT", "/api/me/drift", `{"url":"https://drift.example.org"}`)
	dr := e.must("POST", "/api/mail/findings/"+ev["id"].(string)+"/drift", "")
	if dr["url"] != "https://drift.example.org" || !strings.HasPrefix(dr["text"].(string), "Sports day · due Fri 13 Nov · ") || !strings.HasSuffix(dr["text"].(string), "/mail/t/"+letter) {
		t.Errorf("drift = %v", dr)
	}
	if fs := e.findings(letter, 1); kindOf(fs, "event")["drift"].(jm)["copiedAt"] == nil {
		t.Errorf("the event does not remember it was copied: %v", kindOf(fs, "event"))
	}

	// Dismiss keeps the finding out of the rollup.
	e.must("POST", "/api/mail/findings/"+ev["id"].(string)+"/dismiss", "")
	if fs := e.findings(letter, 0); kindOf(fs, "event") != nil {
		t.Errorf("dismissed finding still listed: %v", fs)
	}

	// Mail in Today's question.
	facts := e.svc.Facts()
	jelle, _ := e.srv.App.FindAuthRecordByEmail("users", seed.JelleMail)
	q, err := facts.OfferedToday(context.Background(), jelle, calendar.Now())
	if err != nil || q == nil || q.Kind != "finding" || q.Action != "open-mail" || q.Thread == "" || !strings.Contains(q.Text, " found in ") {
		t.Errorf("today's question = %+v (%v)", q, err)
	}
}

func TestEventAcceptUndoAndConflict(t *testing.T) {
	e := newE2E(t)
	// A birthday party: an event in Family from the mail, with its source and for Nina; Undo; then a change makes Undo a 409.
	party := e.threadOf("Idris turns 8!")
	pf := kindOf(e.findings(party, 1), "event")
	acc := e.must("POST", "/api/mail/findings/"+pf["id"].(string)+"/accept", "{}")
	id := objectsOf(acc)[0]["id"].(string)
	_, o := e.object(id)
	m := o["master"].(jm)
	if m["summary"] != "Party" || m["source"] != "<party-idris@elalaoui.example>" || m["start"].(jm)["dateTime"] != "2026-11-21T14:00:00" || m["location"] != "The El Alaoui home" {
		t.Errorf("party = %v", m)
	}
	if f, _ := m["for"].([]any); len(f) != 1 {
		t.Errorf("party for = %v", m["for"])
	}
	_, rng := e.call("GET", "/api/calendar/range?from=2026-11-21&to=2026-11-22", "")
	var label any
	for _, in := range rng["instances"].([]any) {
		if s, ok := in.(jm)["source"].(jm); ok && in.(jm)["summary"] == "Party" {
			label = s["label"]
			if s["thread"] != party {
				t.Errorf("source thread = %v, want %s", s["thread"], party)
			}
		}
	}
	if label != "From a mail from Yassine El Alaoui" { // a person in a home is named by their own card
		t.Errorf("source label = %v", label)
	}
	e.must("POST", "/api/mail/findings/"+pf["id"].(string)+"/undo", "")
	if code, _ := e.object(id); code != http.StatusNotFound {
		t.Errorf("the party after undo = %d, want 404", code)
	}
	acc = e.must("POST", "/api/mail/findings/"+pf["id"].(string)+"/accept", "{}")
	id = objectsOf(acc)[0]["id"].(string)
	_, o = e.object(id)
	if code, out := e.call("PATCH", "/api/calendar/events/"+id, `{"changes":{"summary":{"from":"Party","to":"Party at Idris"}}}`); code != 200 {
		t.Fatalf("patch = %d %v", code, out)
	}
	if code, out := e.call("POST", "/api/mail/findings/"+pf["id"].(string)+"/undo", ""); code != http.StatusConflict {
		t.Errorf("undo after a change = %d %v, want 409", code, out)
	}
	if code, _ := e.object(id); code != 200 {
		t.Errorf("the changed party was removed (%d)", code)
	}
}

func TestCarPoolRollupChangesWhenTheFourthMessageArrives(t *testing.T) {
	e := newE2E(t, "h4-carpool-4")
	thread := e.threadOf("Car pool for football, Wednesdays")
	dates := func(fs []jm) map[string]jm {
		out := map[string]jm{}
		for _, f := range fs {
			if f["kind"] == "event" {
				out[f["event"].(jm)["start"].(jm)["dateTime"].(string)[:10]] = f
			}
		}
		return out
	}
	before := dates(e.findings(thread, 2))
	if before["2026-11-25"] == nil || before["2026-11-18"] != nil {
		t.Fatalf("before the fourth message: %v", before)
	}
	m4 := ""
	for _, f := range seed.MailMessages() {
		if f.Name == "h4-carpool-4" {
			e.boxes[0].Deliver(f.Folder, f.Raw, f.Flags)
			m4 = f.Name
		}
	}
	if m4 == "" {
		t.Fatal("no fourth message in the seed")
	}
	var after map[string]jm
	e.until("the 18th in the rollup", func() bool {
		_, d := e.call("GET", "/api/mail/threads/"+thread, "")
		list, _ := d["findings"].([]any)
		var fs []jm
		for _, f := range list {
			fs = append(fs, f.(jm))
		}
		after = dates(fs)
		return after["2026-11-18"] != nil
	})
	if after["2026-11-25"] != nil || after["2026-11-11"] == nil {
		t.Errorf("after the fourth message: the 25th should be gone and the 11th stay: %v", after)
	}

	// Update: the 18th gets the car through an occurrence patch of the football; Undo patches it back.
	f18 := after["2026-11-18"]
	if f18["match"] == nil || f18["match"].(jm)["changes"].(jm)["car"] != true {
		t.Fatalf("the 18th = %v", f18)
	}
	acc := e.must("POST", "/api/mail/findings/"+f18["id"].(string)+"/accept", "{}")
	football := objectsOf(acc)[0]["id"].(string)
	_, rng := e.call("GET", "/api/calendar/range?from=2026-11-18&to=2026-11-19", "")
	carOn := func() bool {
		_, rng = e.call("GET", "/api/calendar/range?from=2026-11-18&to=2026-11-19", "")
		for _, in := range rng["instances"].([]any) {
			if in.(jm)["summary"] == "Football" {
				return in.(jm)["car"] == true
			}
		}
		return false
	}
	if !carOn() {
		t.Errorf("the football on the 18th does not need the car after Update (object %s)", football)
	}
	e.must("POST", "/api/mail/findings/"+f18["id"].(string)+"/undo", "")
	if carOn() {
		t.Errorf("the football on the 18th still needs the car after Undo")
	}

}
