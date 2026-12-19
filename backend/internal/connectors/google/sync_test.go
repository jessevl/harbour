// @file sync_test.go
// @description Sync tests through the registry against the fake Google: calendars and contacts both ways (an edit at Google shows after one check, an edit in Harbour reaches Google with If-Match and only the fields that changed, a new event keeps Harbour's UID, deletions both ways), paging, sync tokens and their expiry (410 and EXPIRED_SYNC_TOKEN), a series with a moved and a cancelled instance through a round trip, a push that meets a newer version, the contacts move that never writes to Google, and live-only mode.
// Used by: go test.
package google_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/connectors/fakes"
)

func (e *env) signedIn(purpose string) (id, cal string) {
	e.t.Helper()
	id = e.signIn("mila", purpose)
	e.waitFirst(id)
	cal = e.collection(id, "calendar")
	e.eventually(10*time.Second, "the events", func() bool { return e.objects(cal) == 4 })
	e.quiet()
	return id, cal
}

func countReq(reqs []string, contains string) int {
	n := 0
	for _, r := range reqs {
		if strings.Contains(r, contains) {
			n++
		}
	}
	return n
}

func TestGoogleCalendarCopyMapsSeriesAndKeepsExtras(t *testing.T) {
	e := newEnv(t)
	_, cal := e.signedIn(`{"calendar":true}`)
	// Paging: 3 per page over 7 items (the series' two instances are separate items).
	if n := countReq(e.g.Requests(), "/calendars/mila.fake@gmail.com/events"); n < 2 {
		t.Errorf("the listing made %d requests, want pages", n)
	}
	series := e.text(cal, e.href(cal, "choir"))
	for _, want := range []string{"UID:choir@google.com", "RRULE:FREQ=WEEKLY;BYDAY=TH;COUNT=8", "EXDATE;TZID=Europe/Amsterdam:20261126T190000", "RECURRENCE-ID;TZID=Europe/Amsterdam:20261119T190000", "SUMMARY:Choir (moved)", "DTSTART;TZID=Europe/Amsterdam:20261112T190000"} {
		if !strings.Contains(series, want) {
			t.Errorf("series lacks %q:\n%s", want, series)
		}
	}
	meet := e.text(cal, e.href(cal, "meet"))
	if !strings.Contains(meet, "X-HARBOUR-GOOGLE;X-FIELD=conferenceData:") || !strings.Contains(meet, "X-FIELD=hangoutLink") || !strings.Contains(meet, "CLASS:PRIVATE") {
		t.Errorf("extras of the meeting:\n%s", meet)
	}
	if b := e.text(cal, e.href(cal, "birthday")); !strings.Contains(b, "DTSTART;VALUE=DATE:20261114") || !strings.Contains(b, "TRANSP:TRANSPARENT") {
		t.Errorf("all-day event:\n%s", b)
	}
	if p := e.text(cal, e.href(cal, "pottery")); !strings.Contains(p, "BEGIN:VALARM") || !strings.Contains(p, "TRIGGER:-PT30M") {
		t.Errorf("reminder:\n%s", p)
	}
}

func TestGoogleCalendarBothWays(t *testing.T) {
	e := newEnv(t)
	id, cal := e.signedIn(`{"calendar":true}`)
	g := e.g
	// An edit at Google shows after one check, found through the sync token (no full listing).
	before := len(g.Requests())
	g.ChangeEvent("pottery", map[string]any{"summary": "Pottery (moved)"})
	e.sync(id)
	href := e.href(cal, "pottery")
	if got := e.text(cal, href); !strings.Contains(got, "SUMMARY:Pottery (moved)") {
		t.Fatalf("the edit at Google did not show:\n%s", got)
	}
	incremental := 0
	for _, r := range g.Requests()[before:] {
		if strings.Contains(r, "/events") && !strings.Contains(r, "/events/") {
			incremental++
		}
	}
	if incremental != 1 {
		t.Errorf("the incremental check made %d list requests, want 1", incremental)
	}
	// An edit in Harbour reaches Google with If-Match, and only the field that changed is sent.
	e.edit(cal, href, "SUMMARY:Pottery (moved)", "SUMMARY:Pottery at home")
	e.sync(id)
	w := g.Writes()
	last := w[len(w)-1]
	if last.Method != "PATCH" || !strings.HasSuffix(last.Path, "/events/pottery") || last.IfMatch == "" {
		t.Fatalf("writes = %+v", w)
	}
	if len(last.Body) != 1 || last.Body["summary"] != "Pottery at home" {
		t.Errorf("the patch carried more than the change: %v", last.Body)
	}
	if got := g.Event("pottery")["summary"]; got != "Pottery at home" {
		t.Errorf("Google holds %v", got)
	}
	e.sync(id) // no echo
	if len(g.Writes()) != len(w) {
		t.Errorf("an echo write: %+v", g.Writes()[len(w):])
	}
	// A new event in Harbour is imported with its own UID.
	nu := string(fakes.DAVEvent("harbour-new@harbour", "School play", "20261120T180000Z"))
	if _, err := e.store.Put(ctx, cal, "play.ics", []byte(nu), calstore.PutOptions{Via: "api", IfNoneMatch: "*"}); err != nil {
		t.Fatal(err)
	}
	e.sync(id)
	if g.EventByUID("harbour-new@harbour") == nil {
		t.Fatal("the new event is not at Google")
	}
	if got := e.text(cal, "play.ics"); !strings.Contains(got, "UID:harbour-new@harbour") {
		t.Errorf("the UID changed:\n%s", got)
	}
	// Deletions both ways.
	g.DeleteEvent("birthday")
	e.sync(id)
	e.eventually(5*time.Second, "the deletion at Google", func() bool { return e.objects(cal) == 4 })
	if err := e.store.Delete(ctx, cal, "play.ics", ""); err != nil {
		t.Fatal(err)
	}
	e.sync(id)
	if g.EventByUID("harbour-new@harbour") != nil {
		t.Error("the deletion in Harbour did not reach Google")
	}
}

func TestGoogleExpiredSyncTokensListInFull(t *testing.T) {
	e := newEnv(t)
	id, cal := e.signedIn(bothParts)
	book := e.collection(id, "addressbook")
	e.eventually(10*time.Second, "the contacts", func() bool { return e.objects(book) == 3 })
	e.quiet()
	e.g.ExpireCalendarSyncTokens()
	e.g.ExpirePeopleSyncTokens()
	e.g.ChangeEvent("meet", map[string]any{"summary": "Parents' evening (moved)"})
	e.g.DeleteEvent("swim") // another calendar: not synced, must not matter
	e.g.DeleteContact("people/c2")
	e.sync(id)
	if got := e.text(cal, e.href(cal, "meet")); !strings.Contains(got, "Parents' evening (moved)") {
		t.Errorf("the full resync missed the change:\n%s", got)
	}
	if e.objects(cal) != 4 {
		t.Errorf("calendar objects = %d", e.objects(cal))
	}
	if e.objects(book) != 2 {
		t.Errorf("contacts after the resync = %d, want 2 (one deleted)", e.objects(book))
	}
}

func TestGoogleSeriesRoundTrip(t *testing.T) {
	e := newEnv(t)
	id, cal := e.signedIn(`{"calendar":true}`)
	g := e.g
	href := e.href(cal, "choir")
	// Editing the series' title in Harbour keeps the moved and the cancelled instance at Google.
	e.edit(cal, href, "SUMMARY:Choir\r\n", "SUMMARY:Choir practice\r\n")
	e.sync(id)
	if got := g.Event("choir")["summary"]; got != "Choir practice" {
		t.Fatalf("Google holds %v", got)
	}
	if moved := g.Event("choir_20261119T180000Z"); moved == nil || moved["summary"] != "Choir (moved)" {
		t.Errorf("the moved instance changed at Google: %v", moved)
	}
	if gone := g.Event("choir_20261126T180000Z"); gone == nil || gone["status"] != "cancelled" {
		t.Errorf("the cancelled instance came back: %v", gone)
	}
	for _, w := range g.Writes() {
		if _, has := w.Body["recurrence"]; has {
			t.Errorf("a recurrence that did not change was sent: %+v", w)
		}
	}
	// The next check finds no difference: nothing is written back, the series keeps its exception.
	n := len(g.Writes())
	e.sync(id)
	if len(g.Writes()) != n {
		t.Errorf("echo writes: %+v", g.Writes()[n:])
	}
	text := e.text(cal, href)
	if !strings.Contains(text, "RECURRENCE-ID;TZID=Europe/Amsterdam:20261119T190000") || !strings.Contains(text, "EXDATE;TZID=Europe/Amsterdam:20261126T190000") {
		t.Errorf("the series lost its exceptions:\n%s", text)
	}
	// Changing the moved instance in Harbour patches that instance.
	e.edit(cal, href, "SUMMARY:Choir (moved)", "SUMMARY:Choir (late)")
	e.sync(id)
	if moved := g.Event("choir_20261119T180000Z"); moved == nil || moved["summary"] != "Choir (late)" {
		t.Errorf("the instance at Google: %v", moved)
	}
	// Cancelling another occurrence in Harbour deletes that instance at Google.
	e.edit(cal, href, "EXDATE;TZID=Europe/Amsterdam:20261126T190000", "EXDATE;TZID=Europe/Amsterdam:20261126T190000\r\nEXDATE;TZID=Europe/Amsterdam:20261203T190000")
	e.sync(id)
	if x := g.Event("choir_20261203T180000Z"); x == nil || x["status"] != "cancelled" {
		t.Errorf("the occurrence was not cancelled at Google: %v", x)
	}
}

func TestGooglePushMeetsANewerVersion(t *testing.T) {
	e := newEnv(t)
	id, cal := e.signedIn(`{"calendar":true}`)
	href := e.href(cal, "pottery")
	e.edit(cal, href, "SUMMARY:Pottery", "SUMMARY:Pottery A")
	e.g.ChangeEvent("pottery", map[string]any{"summary": "Pottery B"})
	e.sync(id)
	if got := e.g.Event("pottery")["summary"]; got != "Pottery B" {
		t.Errorf("the push overwrote Google's newer version: %v", got)
	}
	if got := e.text(cal, href); !strings.Contains(got, "SUMMARY:Pottery B") {
		t.Errorf("Google's version was not kept here:\n%s", got)
	}
	for _, w := range e.g.Writes() {
		t.Errorf("a write reached Google: %+v", w)
	}
}

func TestGoogleContactsBothWays(t *testing.T) {
	e := newEnv(t)
	id := e.signIn("mila", bothParts)
	e.waitFirst(id)
	book := e.collection(id, "addressbook")
	e.eventually(10*time.Second, "the contacts", func() bool { return e.objects(book) == 3 })
	e.quiet()
	href := e.href(book, "people/c1")
	card := e.text(book, href)
	for _, want := range []string{"UID:urn:google:people/c1", "FN:Oma Bakker", "TEL;TYPE=cell:+31 6 1234 5678", "BDAY:19501114", "EMAIL;TYPE=home:oma@example.org"} {
		if !strings.Contains(card, want) {
			t.Errorf("card lacks %q:\n%s", want, card)
		}
	}
	if c2 := e.text(book, e.href(book, "people/c2")); !strings.Contains(c2, "X-HARBOUR-GOOGLE;X-FIELD=urls:") || !strings.Contains(c2, "ORG:De Vries Bouw") || !strings.Contains(c2, "TITLE:Foreman") {
		t.Errorf("c2:\n%s", c2)
	}
	// An edit at Google shows after one check.
	e.g.ChangeContact("people/c1", map[string]any{"phoneNumbers": []any{map[string]any{"value": "+31 6 0000 0000", "type": "mobile"}}})
	e.sync(id)
	if got := e.text(book, href); !strings.Contains(got, "+31 6 0000 0000") {
		t.Errorf("the edit at Google did not show:\n%s", got)
	}
	// An edit in Harbour reaches Google with the etag; what the mapping does not own (urls) is sent back unchanged.
	e.edit(book, e.href(book, "people/c2"), "TITLE:Foreman", "TITLE:Boss")
	e.sync(id)
	c2 := e.g.Contact("people/c2")
	org := c2["organizations"].([]any)[0].(map[string]any)
	if org["title"] != "Boss" || c2["urls"] == nil {
		t.Errorf("Google holds %v", c2)
	}
	w := e.g.Writes()
	if w[len(w)-1].Method != "PATCH" || !strings.HasSuffix(w[len(w)-1].Path, "people/c2:updateContact") {
		t.Errorf("writes = %+v", w)
	}
	// A new card is created at Google; a deletion in Harbour deletes there.
	nu := "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:harbour-card@harbour\r\nFN:Buurvrouw Els\r\nTEL;TYPE=home:020 123 4567\r\nEND:VCARD\r\n"
	if _, err := e.store.Put(ctx, book, "els.vcf", []byte(nu), calstore.PutOptions{Via: "api", IfNoneMatch: "*"}); err != nil {
		t.Fatal(err)
	}
	e.sync(id)
	if e.g.ContactCount() != 4 {
		t.Errorf("contacts at Google = %d, want 4", e.g.ContactCount())
	}
	if got := e.text(book, "els.vcf"); !strings.Contains(got, "UID:harbour-card@harbour") {
		t.Errorf("the card's UID changed:\n%s", got)
	}
	if err := e.store.Delete(ctx, book, "els.vcf", ""); err != nil {
		t.Fatal(err)
	}
	e.sync(id)
	if e.g.ContactCount() != 3 {
		t.Errorf("contacts at Google = %d after the delete, want 3", e.g.ContactCount())
	}
	// A contact deleted at Google leaves here.
	e.g.DeleteContact("people/c3")
	e.sync(id)
	e.eventually(5*time.Second, "the contact to leave", func() bool { return e.objects(book) == 2 })
}

func TestGoogleContactEtagMismatchIsNotRetried(t *testing.T) {
	e := newEnv(t)
	id := e.signIn("mila", bothParts)
	e.waitFirst(id)
	book := e.collection(id, "addressbook")
	e.eventually(10*time.Second, "the contacts", func() bool { return e.objects(book) == 3 })
	e.quiet()
	href := e.href(book, "people/c1")
	e.edit(book, href, "FN:Oma Bakker", "FN:Oma B")
	e.g.ChangeContact("people/c1", map[string]any{"nicknames": []any{map[string]any{"value": "Omi"}}})
	e.sync(id)
	if n := e.g.Contact("people/c1"); n["names"].([]any)[0].(map[string]any)["displayName"] != "Oma Bakker" {
		t.Errorf("a stale update was accepted: %v", n)
	}
	if got := e.text(book, href); !strings.Contains(got, "NICKNAME:Omi") {
		t.Errorf("Google's version was not kept:\n%s", got)
	}
}

func TestGoogleMoveContactsNeverWritesToGoogle(t *testing.T) {
	e := newEnv(t)
	f := e.start("mila", `{"calendar":true,"contacts":"move","returnTo":"/onboarding"}`)
	if code, loc := e.consent(f); code != http.StatusSeeOther || loc != "/onboarding?flow="+str(f["id"]) {
		t.Fatalf("return = %d %s", code, loc)
	}
	done := e.flow("mila", str(f["id"]))
	id := str(done["connector"])
	e.eventually(20*time.Second, "the move to end", func() bool {
		view := e.json(e.do("GET", "/api/connectors/"+id, "mila", ""))
		perms, _ := view["permissions"].(map[string]any)
		return view["moving"] == nil && perms != nil && perms["contacts"] == "none"
	})
	var mine int
	_ = e.srv.App.DB().NewQuery("SELECT COUNT(*) FROM dav_objects o JOIN dav_collections c ON c.id = o.collection WHERE c.owner = {:u} AND c.kind = 'addressbook' AND c.connector = '' AND o.deletedAt = ''").
		Bind(map[string]any{"u": e.people["mila"].Id}).Row(&mine)
	if mine < 3 {
		t.Errorf("only %d contacts were moved into Harbour", mine)
	}
	if w := e.g.Writes(); len(w) != 0 {
		t.Errorf("a move wrote to Google: %+v", w)
	}
	if e.g.ContactCount() != 3 {
		t.Errorf("Google's contacts changed: %d", e.g.ContactCount())
	}
}

func TestGoogleLiveModeServesFromMemoryAndWritesThrough(t *testing.T) {
	e := newEnv(t)
	id, cal := e.signedIn(`{"calendar":true}`)
	if rec := e.do("PATCH", "/api/connectors/"+id, "mila", `{"copyMode":"live"}`); rec.Code != http.StatusOK {
		t.Fatalf("live = %d %s", rec.Code, rec.Body.String())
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
		return err == nil && len(list) == 4
	})
	nu := string(fakes.DAVEvent("live-new@harbour", "Live write", "20261121T100000Z"))
	if _, err := e.store.Put(ctx, cal, "live.ics", []byte(nu), calstore.PutOptions{Via: "api", IfNoneMatch: "*"}); err != nil {
		t.Fatalf("live write: %v", err)
	}
	if e.g.EventByUID("live-new@harbour") == nil {
		t.Error("the live write did not reach Google")
	}
	e.g.Down(true)
	_, err := e.store.Put(ctx, cal, "down.ics", []byte(strings.Replace(nu, "live-new", "live-two", 1)), calstore.PutOptions{Via: "api", IfNoneMatch: "*"})
	e.g.Down(false)
	if err == nil {
		t.Error("a live write with Google down must fail")
	}
}
