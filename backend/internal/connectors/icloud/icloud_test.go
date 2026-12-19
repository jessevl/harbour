// @file icloud_test.go
// @description Tests iCloud against the fake: the app password check (422), discovery through the p42 home host, the collections offered (a Reminders list is not, a mixed calendar is, for its events), calendar and contacts both ways through the registry (an edit at Apple shows after one check, an edit in Harbour reaches Apple with If-Match, a deletion both ways, the provider wins a conflict), the bytes kept as the server sent them, and a revoked password.
// Used by: go test.
package icloud_test

import (
	"net/http"
	"strings"
	"testing"

	"harbour/internal/calstore"
	"harbour/internal/connectors/fakes"
)

func TestICloudWrongPasswordIsRefusedAndNothingStored(t *testing.T) {
	e := newEnv(t)
	e.set.ICloud.Password("zzzz-zzzz-zzzz-zzzz")
	rec := e.do("POST", "/api/connect/icloud", "mila", bothParts)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Apple did not accept") {
		t.Fatalf("wrong password = %d %s", rec.Code, rec.Body.String())
	}
	var n int
	_ = e.srv.App.DB().NewQuery("SELECT COUNT(*) FROM connectors").Row(&n)
	if n != 0 {
		t.Errorf("%d connectors stored after a refused password", n)
	}
	for body, want := range map[string]int{
		`{"email":"mila@icloud.com","appPassword":"not-an-app-password","calendar":true}`:                  http.StatusBadRequest,
		`{"email":"nope","appPassword":"` + appPassword + `","calendar":true}`:                             http.StatusBadRequest,
		`{"email":"mila@icloud.com","appPassword":"` + appPassword + `","contacts":"none"}`:                http.StatusBadRequest,
		`{"email":"mila@icloud.com","appPassword":"` + appPassword + `","calendar":true,"returnTo":"//x"}`: http.StatusBadRequest,
	} {
		if got := e.do("POST", "/api/connect/icloud", "mila", body).Code; got != want {
			t.Errorf("%s = %d, want %d", body, got, want)
		}
	}
	if got := e.do("POST", "/api/connect/icloud", "nina", bothParts).Code; got != http.StatusForbidden {
		t.Errorf("a kid connected iCloud: %d", got)
	}
	if got := e.srv.Do(testutilRequest("POST", "/api/connect/icloud", bothParts)).Code; got != http.StatusUnauthorized {
		t.Errorf("anonymous = %d", got)
	}
}

func TestICloudOffersEventCalendarsOnly(t *testing.T) {
	e := newEnv(t)
	id := e.connect(bothParts)
	view := e.json(e.do("GET", "/api/connectors/"+id, "mila", ""))
	names := map[string]bool{}
	selected := map[string]bool{}
	for _, c := range view["collections"].([]any) {
		m := c.(map[string]any)
		names[str(m["name"])] = true
		selected[str(m["name"])] = m["selected"] == true
	}
	e.eventually(10*1e9, "the first check", func() bool {
		return str(e.json(e.do("GET", "/api/connectors/"+id, "mila", ""))["state"]) == "ok"
	})
	view = e.json(e.do("GET", "/api/connectors/"+id, "mila", ""))
	names = map[string]bool{}
	for _, c := range view["collections"].([]any) {
		m := c.(map[string]any)
		names[str(m["name"])] = true
		selected[str(m["name"])] = m["selected"] == true
	}
	for _, want := range []string{"Home", "Work", "Mixed", "Contacts"} {
		if !names[want] {
			t.Errorf("%s is not offered: %v", want, names)
		}
	}
	if names["Reminders"] {
		t.Error("a VTODO-only collection is offered")
	}
	if !selected["Home"] || selected["Work"] || !selected["Contacts"] {
		t.Errorf("selected = %v, want the primary calendar and the book only", selected)
	}
	if view["provider"] != "icloud" || view["account"] != icloudMail || view["label"] != "iCloud" {
		t.Errorf("connector = %v", view)
	}
	if strings.Contains(e.do("GET", "/api/connectors", "mila", "").Body.String(), appPassword) {
		t.Error("the app password is in an answer")
	}
}

func TestICloudCalendarBothWaysWithRawBytes(t *testing.T) {
	e := newEnv(t)
	id := e.connect(bothParts)
	home := e.collection(id, "Home")
	e.eventually(10*1e9, "the events", func() bool { return e.objects(home) == 2 })
	fk := e.set.ICloud
	homePath := fk.Path("Home")

	// Stored as the server sent them, unknown properties included.
	want, _ := fk.Object(homePath, "e1.ics")
	href := e.hrefOf(home, "e1.ics")
	if got := e.text(home, href); got != string(want) || !strings.Contains(got, "X-FAKE-UNKNOWN;X-PARAM=1:keep this line") {
		t.Fatalf("stored text differs from the server's:\n%q\n%q", got, want)
	}

	// An edit at Apple shows after one check.
	fk.Set(homePath, "e1.ics", fakes.DAVEvent("fake-e1@dav", "Dentist (moved)", "20261110T110000Z"))
	e.sync(id)
	if got := e.text(home, href); !strings.Contains(got, "Dentist (moved)") {
		t.Fatalf("the edit at the provider did not show:\n%s", got)
	}

	// An edit in Harbour that touches only an X-HARBOUR line reaches Apple with If-Match, and the rest comes back byte for byte.
	obj, _ := e.store.Object(ctx, home, href)
	edited := strings.Replace(string(obj.Data), "SUMMARY:Dentist (moved)", "SUMMARY:Dentist (moved)\r\nX-HARBOUR-FOR:person-1", 1)
	if _, err := e.store.Put(ctx, home, href, []byte(edited), calstore.PutOptions{Via: "api", IfMatch: obj.ETag}); err != nil {
		t.Fatal(err)
	}
	e.sync(id)
	got, _ := fk.Object(homePath, "e1.ics")
	if string(got) != edited {
		t.Fatalf("what Apple holds is not what Harbour stored:\n%q\n%q", got, edited)
	}
	if !strings.Contains(string(got), "X-FAKE-UNKNOWN;X-PARAM=1:keep this line") {
		t.Error("the unknown property was lost")
	}
	w := fk.Writes()
	if len(w) != 1 || w[0].Method != "PUT" || w[0].IfMatch == "" || w[0].IfNoneMatch != "" {
		t.Errorf("writes = %+v, want one PUT with If-Match", w)
	}
	e.sync(id) // the echo of our own write is not written again
	if len(fk.Writes()) != 1 {
		t.Errorf("an echo write: %+v", fk.Writes())
	}

	// A new event in Harbour is created at Apple with If-None-Match.
	nu := string(fakes.DAVEvent("harbour-new@harbour", "School play", "20261120T180000Z"))
	if _, err := e.store.Put(ctx, home, "play.ics", []byte(nu), calstore.PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	e.sync(id)
	found := false
	for _, n := range fk.Names(homePath) {
		if o, _ := fk.Object(homePath, n); strings.Contains(string(o), "harbour-new@harbour") {
			found = true
		}
	}
	if w := fk.Writes(); !found || w[len(w)-1].IfNoneMatch != "*" {
		t.Errorf("the new event is not at Apple: found %v, writes %+v", found, w)
	}

	// A deletion at Apple removes it here; a deletion in Harbour removes it there.
	fk.Remove(homePath, "e2.ics")
	e.sync(id)
	e.eventually(5*1e9, "the deletion", func() bool { return e.objects(home) == 2 })
	if err := e.store.Delete(ctx, home, "play.ics", ""); err != nil {
		t.Fatal(err)
	}
	e.sync(id)
	for _, n := range fk.Names(homePath) {
		if o, _ := fk.Object(homePath, n); strings.Contains(string(o), "harbour-new@harbour") {
			t.Error("the deletion in Harbour did not reach Apple")
		}
	}
}

func TestICloudProviderWinsAConflict(t *testing.T) {
	e := newEnv(t)
	id := e.connect(bothParts)
	home := e.collection(id, "Home")
	e.eventually(10*1e9, "the events", func() bool { return e.objects(home) == 2 })
	fk := e.set.ICloud
	href := e.hrefOf(home, "e1.ics")
	obj, _ := e.store.Object(ctx, home, href)
	if _, err := e.store.Put(ctx, home, href, []byte(strings.Replace(string(obj.Data), "Dentist", "Dentist here", 1)), calstore.PutOptions{Via: "api", IfMatch: obj.ETag}); err != nil {
		t.Fatal(err)
	}
	fk.Set(fk.Path("Home"), "e1.ics", fakes.DAVEvent("fake-e1@dav", "Dentist there", "20261110T100000Z"))
	e.sync(id)
	if got := e.text(home, href); !strings.Contains(got, "Dentist there") {
		t.Errorf("the provider's version was not kept:\n%s", got)
	}
}

func TestICloudContactsBothWays(t *testing.T) {
	e := newEnv(t)
	id := e.connect(bothParts)
	book := e.collection(id, "Contacts")
	e.eventually(10*1e9, "the contacts", func() bool { return e.objects(book) == 2 })
	fk := e.set.ICloud
	p := fk.Path("Contacts")
	fk.Set(p, "c1.vcf", fakes.DAVCard("fake-c1@dav", "Opa Bakker-de Vries"))
	e.sync(id)
	href := e.hrefOf(book, "c1.vcf")
	if got := e.text(book, href); !strings.Contains(got, "FN:Opa Bakker-de Vries") {
		t.Errorf("the contact did not change:\n%s", got)
	}
	obj, _ := e.store.Object(ctx, book, href)
	edited := strings.Replace(string(obj.Data), "FN:Opa Bakker-de Vries", "FN:Opa B.", 1)
	if _, err := e.store.Put(ctx, book, href, []byte(edited), calstore.PutOptions{Via: "api", IfMatch: obj.ETag}); err != nil {
		t.Fatal(err)
	}
	e.sync(id)
	if got, _ := fk.Object(p, "c1.vcf"); string(got) != edited {
		t.Errorf("the edit did not reach the book:\n%q", got)
	}
}

func TestICloudTasksAreNeverTouched(t *testing.T) {
	e := newEnv(t)
	id := e.connect(`{"email":"` + icloudMail + `","appPassword":"` + appPassword + `","calendar":true}`)
	e.collection(id, "Home")
	// Select the mixed calendar.
	view := e.json(e.do("GET", "/api/connectors/"+id, "mila", ""))
	var rid string
	for _, c := range view["collections"].([]any) {
		if m := c.(map[string]any); m["name"] == "Mixed" {
			rid = str(m["id"])
		}
	}
	if rec := e.do("PATCH", "/api/connectors/"+id, "mila", `{"collections":[{"id":"`+rid+`","selected":true}]}`); rec.Code != http.StatusOK {
		t.Fatalf("select Mixed = %d %s", rec.Code, rec.Body.String())
	}
	mixed := e.collection(id, "Mixed")
	e.sync(id)
	e.eventually(10*1e9, "the mixed calendar", func() bool { return e.objects(mixed) == 1 })
	fk := e.set.ICloud
	m := fk.Path("Mixed")
	if got, _ := fk.Object(m, "m2.ics"); !strings.Contains(string(got), "VTODO") {
		t.Fatal("the task disappeared at the provider")
	}
	e.sync(id)
	for _, w := range fk.Writes() {
		t.Errorf("a write reached the provider: %+v", w)
	}
}

func TestICloudRevokedPasswordIsRevoked(t *testing.T) {
	e := newEnv(t)
	id := e.connect(bothParts)
	e.collection(id, "Home")
	e.set.ICloud.Revoke()
	if _, err := e.reg.Sync(ctx, id); err == nil {
		t.Fatal("a refused password did not fail the check")
	}
	view := e.json(e.do("GET", "/api/connectors/"+id, "mila", ""))
	if view["state"] != "revoked" {
		t.Errorf("state = %v", view["state"])
	}
	// Signing in again with the same account reconnects it.
	e.set.ICloud.Restore()
	if again := e.connect(bothParts); again != id {
		t.Errorf("reconnect made a new connector %s", again)
	}
	e.eventually(10*1e9, "ok again", func() bool { return str(e.json(e.do("GET", "/api/connectors/"+id, "mila", ""))["state"]) == "ok" })
}

func TestICloudDownIsFailingAfterThreeChecks(t *testing.T) {
	e := newEnv(t)
	id := e.connect(bothParts)
	e.collection(id, "Home")
	e.set.ICloud.Down(true)
	for range 3 {
		_, _ = e.reg.Sync(ctx, id)
	}
	view := e.json(e.do("GET", "/api/connectors/"+id, "mila", ""))
	if view["state"] != "failing" || !strings.Contains(str(view["stateWords"]), "iCloud") {
		t.Errorf("state = %v %v", view["state"], view["stateWords"])
	}
}
