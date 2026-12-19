// @file sync_test.go
// @description Sync tests through the registry against the fake Graph: calendar and contacts both ways (an edit at Outlook shows after one check, an edit in Harbour reaches Graph with If-Match, a conflict keeps Outlook's version with a history line, a new event keeps Harbour's UID, deletions both ways), no echo writes, a 429 recorded as rate-limited, and live-only mode served from memory with writes going to Graph.
// Used by: go test.
package msgraph_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"harbour/internal/calstore"
)

func (e *env) href(collection, remoteID string) string {
	e.t.Helper()
	var h string
	if err := e.srv.App.DB().NewQuery("SELECT href FROM connector_items WHERE collection = {:c} AND remoteId = {:r}").Bind(map[string]any{"c": collection, "r": remoteID}).Row(&h); err != nil {
		e.t.Fatalf("no item %s: %v", remoteID, err)
	}
	return h
}

func (e *env) text(collection, href string) string {
	e.t.Helper()
	o, err := e.store.Object(ctx, collection, href)
	if err != nil {
		e.t.Fatal(err)
	}
	return string(o.Data)
}

func (e *env) sync(connector string) {
	e.t.Helper()
	if _, err := e.reg.Sync(ctx, connector); err != nil {
		e.t.Fatalf("sync: %v", err)
	}
}

// edit rewrites a stored object in Harbour (an app write).
func (e *env) edit(collection, href, from, to string) {
	e.t.Helper()
	o, err := e.store.Object(ctx, collection, href)
	if err != nil {
		e.t.Fatal(err)
	}
	if !strings.Contains(string(o.Data), from) {
		e.t.Fatalf("%q is not in\n%s", from, o.Data)
	}
	if _, err := e.store.Put(ctx, collection, href, []byte(strings.Replace(string(o.Data), from, to, 1)), calstore.PutOptions{Via: "api", IfMatch: o.ETag}); err != nil {
		e.t.Fatal(err)
	}
}

func subject(e *env, id string) string {
	j := e.ms.EventJSON(id)
	if j == nil {
		return "<gone>"
	}
	return str(j["subject"])
}

func TestCalendarSyncsBothWays(t *testing.T) {
	e := newEnv(t)
	cid := e.signIn("mila", `{"calendar": true}`)
	cal := e.collection(cid, "calendar")
	events, _ := e.ms.Counts()
	e.eventually(20*time.Second, "the first copy", func() bool { return e.objects(cal) == events-1 })
	if e.record("connectors", cid).GetString("state") != "ok" {
		e.sync(cid)
	}
	href := e.href(cal, "ev-week-1")

	// An edit at Outlook shows after one check.
	e.ms.RenameEvent("ev-week-1", "Dentist Nina (moved)")
	e.sync(cid)
	if !strings.Contains(e.text(cal, href), "SUMMARY:Dentist Nina (moved)") {
		t.Fatalf("the remote edit did not arrive:\n%s", e.text(cal, href))
	}
	if n := len(e.ms.Writes()); n != 0 {
		t.Fatalf("pulling wrote %d times", n)
	}

	// An edit in Harbour reaches Graph with If-Match, once, and does not echo.
	before := e.ms.EventJSON("ev-week-1")
	e.edit(cal, href, "SUMMARY:Dentist Nina (moved)", "SUMMARY:Dentist Nina (here)")
	e.sync(cid)
	w := e.ms.Writes()
	if len(w) != 1 || w[0].Method != "PATCH" || !strings.HasSuffix(w[0].Path, "/me/events/ev-week-1") || w[0].IfMatch != str(before["@odata.etag"]) {
		t.Fatalf("writes = %+v (want one PATCH with If-Match %v)", w, before["@odata.etag"])
	}
	if got := subject(e, "ev-week-1"); got != "Dentist Nina (here)" {
		t.Fatalf("Outlook has %q", got)
	}
	etag := func() string { o, _ := e.store.Object(ctx, cal, href); return o.ETag }
	was := etag()
	e.sync(cid)
	e.sync(cid)
	if len(e.ms.Writes()) != 1 || etag() != was {
		t.Errorf("an unchanged check wrote: %d writes, etag %s -> %s", len(e.ms.Writes()), was, etag())
	}

	// Both sides changed: Outlook's version stays and the history says so.
	e.edit(cal, href, "SUMMARY:Dentist Nina (here)", "SUMMARY:Dentist Nina (local)")
	e.ms.RenameEvent("ev-week-1", "Dentist Nina (remote)")
	e.sync(cid)
	if !strings.Contains(e.text(cal, href), "SUMMARY:Dentist Nina (remote)") || len(e.ms.Writes()) != 1 {
		t.Errorf("provider must win: writes %d\n%s", len(e.ms.Writes()), e.text(cal, href))
	}
	hist := e.do("GET", "/api/connectors/"+cid+"/history", "mila", "")
	if !strings.Contains(hist.Body.String(), "Changed at Outlook and here; Outlook's version kept") {
		t.Errorf("history = %s", hist.Body.String())
	}

	// A new event made in Harbour is created at Graph and keeps Harbour's UID when Outlook later changes it.
	mine := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//test//EN\r\nBEGIN:VEVENT\r\nUID:mine@harbour.test\r\nDTSTAMP:20261101T080000Z\r\nDTSTART;TZID=Europe/Amsterdam:20261120T100000\r\nDTEND;TZID=Europe/Amsterdam:20261120T110000\r\nSUMMARY:Made in Harbour\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if _, err := e.store.Put(ctx, cal, "mine.ics", []byte(mine), calstore.PutOptions{Via: "api", IfNoneMatch: "*"}); err != nil {
		t.Fatal(err)
	}
	e.sync(cid)
	var created string
	for _, w := range e.ms.Writes() {
		if w.Method == "POST" {
			created = str(w.Body["subject"])
		}
	}
	if created != "Made in Harbour" {
		t.Fatalf("the new event did not reach Graph: %+v", e.ms.Writes())
	}
	remoteID := ""
	_ = e.srv.App.DB().NewQuery("SELECT remoteId FROM connector_items WHERE collection = {:c} AND href = 'mine.ics'").Bind(map[string]any{"c": cal}).Row(&remoteID)
	if !strings.HasPrefix(remoteID, "ev-new-") {
		t.Fatalf("remote id = %q", remoteID)
	}
	if j := e.ms.EventJSON(remoteID); str(sub(j, "start")["dateTime"]) != "2026-11-20T09:00:00.0000000" {
		t.Errorf("10:00 Amsterdam must be 09:00Z at Graph, got %v", j["start"])
	}
	e.ms.RenameEvent(remoteID, "Made in Harbour (edited at Outlook)")
	e.sync(cid)
	text := e.text(cal, "mine.ics")
	if !strings.Contains(text, "UID:mine@harbour.test") || !strings.Contains(text, "SUMMARY:Made in Harbour (edited at Outlook)") {
		t.Errorf("Harbour's UID must stay:\n%s", text)
	}
	if e.objects(cal) != events {
		t.Errorf("objects = %d, want %d", e.objects(cal), events)
	}

	// Deletions both ways.
	e.ms.DeleteEvent("ev-week-2")
	e.sync(cid)
	if e.objects(cal) != events-1 {
		t.Errorf("a deletion at Outlook left %d objects", e.objects(cal))
	}
	if err := e.store.Delete(ctx, cal, e.href(cal, "ev-week-3"), ""); err != nil {
		t.Fatal(err)
	}
	e.sync(cid)
	if subject(e, "ev-week-3") != "<gone>" {
		t.Error("a deletion in Harbour did not reach Graph")
	}
}

func TestContactsSyncBothWays(t *testing.T) {
	e := newEnv(t)
	cid := e.signIn("mila", `{"contacts": "keep"}`)
	book := e.collection(cid, "addressbook")
	e.eventually(20*time.Second, "312 contacts", func() bool { return e.objects(book) == 312 })
	href := e.href(book, "ct-0000")
	if !strings.Contains(e.text(book, href), "FN:Anna Bakker") {
		t.Fatalf("card:\n%s", e.text(book, href))
	}
	e.ms.RenameContact("ct-0000", "Anna de Bakker")
	e.sync(cid)
	if !strings.Contains(e.text(book, href), "FN:Anna de Bakker") {
		t.Errorf("remote rename did not arrive:\n%s", e.text(book, href))
	}
	e.edit(book, href, "TITLE:Engineer", "TITLE:Chef")
	if strings.Contains(e.text(book, href), "TITLE:Chef") {
		e.sync(cid)
	} else { // this card has no title: add a note instead
		e.edit(book, href, "END:VCARD", "NOTE:Called back\r\nEND:VCARD")
		e.sync(cid)
	}
	var patched bool
	for _, w := range e.ms.Writes() {
		patched = patched || (w.Method == "PATCH" && strings.HasSuffix(w.Path, "/me/contacts/ct-0000") && w.IfMatch != "")
	}
	if !patched {
		t.Fatalf("no PATCH with If-Match: %+v", e.ms.Writes())
	}
	// A new card, then its deletion.
	card := "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:11111111-2222-3333-4444-555555555555\r\nFN:Brand New\r\nEMAIL:new@example.com\r\nEND:VCARD\r\n"
	if _, err := e.store.Put(ctx, book, "new.vcf", []byte(card), calstore.PutOptions{Via: "api", IfNoneMatch: "*"}); err != nil {
		t.Fatal(err)
	}
	e.sync(cid)
	if _, n := e.ms.Counts(); n != 313 {
		t.Fatalf("Outlook has %d contacts, want 313", n)
	}
	e.sync(cid)
	if e.objects(book) != 313 {
		t.Errorf("objects = %d after the echo, want 313", e.objects(book))
	}
	if err := e.store.Delete(ctx, book, "new.vcf", ""); err != nil {
		t.Fatal(err)
	}
	e.sync(cid)
	if _, n := e.ms.Counts(); n != 312 {
		t.Errorf("Outlook has %d contacts after the delete, want 312", n)
	}
}

func TestRateLimitIsRecordedAndDelaysTheNextCheck(t *testing.T) {
	e := newEnv(t)
	cid := e.signIn("mila", `{"calendar": true}`)
	e.collection(cid, "calendar")
	e.eventually(20*time.Second, "ok", func() bool { return e.record("connectors", cid).GetString("state") == "ok" })
	// Graph answers 429 until this check has run: the jobs poll every 20 ms, so a background check may take a single 429 first.
	e.ms.Throttle(1000)
	if _, err := e.reg.Sync(ctx, cid); err == nil {
		t.Fatal("a 429 must fail the check")
	}
	hist := e.do("GET", "/api/connectors/"+cid+"/history", "mila", "")
	if !strings.Contains(hist.Body.String(), `"error":"rate-limited"`) {
		t.Errorf("history = %s", hist.Body.String())
	}
	next := e.record("connectors", cid).GetDateTime("nextSyncAt").Time()
	if next.Before(msNow().Add(time.Minute)) {
		t.Errorf("the next check is at %s, not delayed", next)
	}
	e.ms.Throttle(0)
}

func TestLiveModeServesFromMemoryAndWritesToGraph(t *testing.T) {
	e := newEnv(t)
	cid := e.signIn("mila", `{"calendar": true}`)
	cal := e.collection(cid, "calendar")
	events, _ := e.ms.Counts()
	e.eventually(20*time.Second, "the copy", func() bool { return e.objects(cal) == events-1 })
	if rec := e.do("PATCH", "/api/connectors/"+cid, "mila", `{"copyMode": "live"}`); rec.Code != http.StatusOK {
		t.Fatalf("PATCH live = %d %s", rec.Code, rec.Body.String())
	}
	var c *calstore.Collection
	e.eventually(20*time.Second, "live mode", func() bool {
		cc, err := e.store.Collection(ctx, cal)
		c = cc
		return err == nil && cc.Computed == "connector" && e.objects(cal) == 0
	})
	live, ok := e.store.ComputedFor(c.Computed)
	if !ok {
		t.Fatal("no live provider")
	}
	e.eventually(20*time.Second, "the mirror", func() bool {
		list, err := live.List(ctx, e.people["mila"].Id, c)
		return err == nil && len(list) == events-1
	})
	mine := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//test//EN\r\nBEGIN:VEVENT\r\nUID:live@harbour.test\r\nDTSTAMP:20261101T080000Z\r\nDTSTART:20261121T100000Z\r\nDTEND:20261121T110000Z\r\nSUMMARY:Live write\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if _, err := e.store.Put(ctx, cal, "live.ics", []byte(mine), calstore.PutOptions{Via: "api", IfNoneMatch: "*"}); err != nil {
		t.Fatal(err)
	}
	var posts int
	for _, w := range e.ms.Writes() {
		if w.Method == "POST" && str(w.Body["subject"]) == "Live write" {
			posts++
		}
	}
	if posts != 1 {
		t.Errorf("writes = %+v", e.ms.Writes())
	}
	e.ms.Down(true)
	_, err := e.store.Put(ctx, cal, "down.ics", []byte(strings.Replace(mine, "live@", "down@", 1)), calstore.PutOptions{Via: "api", IfNoneMatch: "*"})
	e.ms.Down(false)
	if err == nil {
		t.Error("a live write while Outlook is down must fail")
	}
}
