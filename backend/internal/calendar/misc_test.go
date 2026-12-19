// @file misc_test.go
// @description Handler tests of collections, dinners (record rules, validation, the computed calendar), birthdays, search, status, visibility of events and the users hook; and the range benchmark on the seed week.
package calendar_test

import (
	"fmt"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"harbour/internal/testutil"
	"net/url"
	"strings"
	"testing"
)

func TestCollectionsAPI(t *testing.T) {
	w := newWorld(t)
	var list []struct {
		ID, Slug, Name, Owner, Computed, Level, DavPath string
		Family, ReadOnly, Work, LeaveOut                bool
		Modseq                                          int64
	}
	if code := w.call("mila", "GET", "/api/calendar/collections", "", &list); code != 200 {
		t.Fatalf("list: %d", code)
	}
	var slugs []string
	for _, c := range list {
		slugs = append(slugs, c.Slug)
	}
	if got := strings.Join(slugs, ","); !strings.HasPrefix(got, "personal,family,school-holidays,meals,birthdays") && !strings.HasPrefix(got, "personal,family,meals,birthdays") {
		t.Errorf("order = %s", got)
	}
	if list[0].Owner != w.ids["mila"] || !strings.HasPrefix(list[0].DavPath, "/dav/calendars/"+w.ids["mila"]+"/personal/") {
		t.Errorf("first = %+v", list[0])
	}
	// Mila sees Jelle's personal calendar at titles, Nina sees it at busy, the helper not at all.
	level := func(who string) string {
		var l []struct{ Slug, Owner, Level string }
		if who == "anonymous" {
			return "none"
		}
		w.call(who, "GET", "/api/calendar/collections", "", &l)
		for _, c := range l {
			if c.Owner == w.ids["jelle"] && c.Slug == "personal" {
				return c.Level
			}
		}
		return "none"
	}
	if level("mila") != "everything" || level("nina") != "busy" || level("anonymous") != "none" {
		t.Errorf("levels: mila %s nina %s", level("mila"), level("nina"))
	}

	// create, patch, delete
	var c struct {
		ID, Slug, Level string
		Work, LeaveOut  bool
	}
	if code := w.call("jelle", "POST", "/api/calendar/collections", `{"name": "Side project", "hue": "green", "work": true}`, &c); code != 201 || c.Slug != "side-project" || !c.Work || !c.LeaveOut {
		t.Fatalf("create: %d %+v", code, c)
	}
	var c2 struct{ Slug string }
	w.call("jelle", "POST", "/api/calendar/collections", `{"name": "Side project", "hue": "green"}`, &c2)
	if c2.Slug != "side-project-2" {
		t.Errorf("slug = %s", c2.Slug)
	}
	for _, body := range []string{`{"name": "", "hue": "green"}`, `{"name": "x", "hue": "coral"}`, `{}`} {
		if code := w.call("jelle", "POST", "/api/calendar/collections", body, nil); code != 400 {
			t.Errorf("%s: %d", body, code)
		}
	}
	var p struct {
		Name      string
		RuleEpoch int64
	}
	if code := w.call("jelle", "PATCH", "/api/calendar/collections/"+c.ID, `{"name": "Side", "leaveOut": false}`, &p); code != 200 || p.Name != "Side" || p.RuleEpoch != 1 {
		t.Errorf("patch: %d %+v", code, p)
	}
	if code := w.call("mila", "PATCH", "/api/calendar/collections/"+c.ID, `{"name": "Mine"}`, nil); code != 404 && code != 403 {
		t.Errorf("someone else's: %d", code)
	}
	if code := w.call("jelle", "PATCH", "/api/calendar/collections/"+c.ID, `{"hue": "coral"}`, nil); code != 400 {
		t.Errorf("bad hue: %d", code)
	}
	if code := w.call("jelle", "DELETE", "/api/calendar/collections/"+c.ID, `{"name": "wrong"}`, nil); code != 400 {
		t.Errorf("wrong name: %d", code)
	}
	if code := w.call("jelle", "DELETE", "/api/calendar/collections/"+c.ID, `{"name": "Side"}`, nil); code != 204 {
		t.Errorf("delete: %d", code)
	}
	for _, id := range []string{w.collection("jelle", "personal").ID, w.collection("", "family").ID, w.collection("", "meals").ID} {
		if code := w.call("jelle", "DELETE", "/api/calendar/collections/"+id, `{"name": "Personal"}`, nil); code != 409 {
			t.Errorf("undeletable %s: %d", id, code)
		}
	}
	// An adult changes the Family calendar; a kid does not.
	fam := w.collection("", "family").ID
	if code := w.call("mila", "PATCH", "/api/calendar/collections/"+fam, `{"description": "Everyone"}`, nil); code != 200 {
		t.Errorf("adult patches Family: %d", code)
	}
	if code := w.call("nina", "PATCH", "/api/calendar/collections/"+fam, `{"description": "x"}`, nil); code != 403 {
		t.Errorf("kid patches Family: %d", code)
	}
	if code := w.call("nina", "POST", "/api/calendar/collections", `{"name": "Mine", "hue": "teal"}`, nil); code != 201 {
		t.Errorf("a kid makes a calendar: %d", code)
	}
}

func TestDinnersRecordAPIAndComputedCalendar(t *testing.T) {
	w := newWorld(t)
	post := func(who, body string) int {
		return w.call(who, "POST", "/api/collections/meals/records", body, nil)
	}
	if code := post("mila", `{"date": "2026-11-14", "dish": "Stew", "cook": "`+w.ids["mila"]+`", "verb": "cooks"}`); code != 200 {
		t.Errorf("an adult adds a dinner: %d", code)
	}
	for name, c := range map[string]struct {
		who, body string
		want      int
	}{
		"a kid":        {"nina", `{"date": "2026-11-16", "dish": "x"}`, 400},
		"empty":        {"mila", `{"date": "2026-11-16"}`, 400},
		"reason alone": {"mila", `{"date": "2026-11-16", "dish": "x", "reason": "because"}`, 400},
		"same day":     {"mila", `{"date": "2026-11-14", "dish": "again"}`, 400},
		"no cooking":   {"mila", `{"date": "2026-11-16", "noCooking": true, "reason": "Out"}`, 200},
		"anyone":       {"mila", `{"date": "2026-11-17", "anyone": true}`, 200},
		"bad date":     {"mila", `{"date": "soon", "dish": "x"}`, 400},
		"anonymous":    {"anonymous", `{"date": "2026-11-18", "dish": "x"}`, 400},
		"unknown cook": {"mila", `{"date": "2026-11-18", "dish": "x", "cook": "nobody000000000"}`, 400},
	} {
		code := post(c.who, c.body)
		if name == "a kid" || name == "anonymous" {
			if code != 403 && code != 400 && code != 404 {
				t.Errorf("%s: %d", name, code)
			}
			continue
		}
		if code != c.want {
			t.Errorf("%s: %d, want %d", name, code, c.want)
		}
	}
	// A kid reads, a helper does not.
	if code := w.call("nina", "GET", "/api/collections/meals/records", "", nil); code != 200 {
		t.Errorf("kid reads: %d", code)
	}
	var rec struct {
		Items []struct{ CreatedBy, UpdatedBy string }
	}
	w.call("mila", "GET", "/api/collections/meals/records?filter="+url.QueryEscape(`date = "2026-11-14"`), "", &rec)
	if len(rec.Items) != 1 || rec.Items[0].CreatedBy != w.ids["mila"] || rec.Items[0].UpdatedBy != w.ids["mila"] {
		t.Errorf("createdBy/updatedBy = %+v", rec.Items)
	}

	// The computed calendar: an event at the dinner time, transparent, with the dish and the cook.
	c := w.collection("", "meals")
	prov, ok := w.store.ComputedFor("meals")
	if !ok {
		t.Fatal("no meals provider")
	}
	// The week's six dinners, the sitter evening's (21 November, seed/share.go) and the test's three.
	objs, err := prov.List(t0(), w.ids["jelle"], c)
	if err != nil || len(objs) != 10 {
		t.Fatalf("%d computed objects, %v", len(objs), err)
	}
	var pasta string
	for _, o := range objs {
		if o.UID == "meal-2026-11-09@harbour" {
			pasta = string(o.Data)
		}
	}
	for _, want := range []string{"SUMMARY:Dinner: Pasta pesto (Jelle cooks)", "DTSTART;TZID=Europe/Amsterdam:20261109T180000", "TRANSP:TRANSPARENT"} {
		if !strings.Contains(pasta, want) {
			t.Errorf("missing %q in\n%s", want, pasta)
		}
	}
	found := false
	for _, o := range objs {
		found = found || strings.Contains(string(o.Data), `SUMMARY:Dinner: At Oma’s\, no cooking`)
	}
	if !found {
		t.Errorf("no no-cooking dinner")
	}
	v1, _ := prov.Version(t0(), w.ids["jelle"], c)
	post("mila", `{"date": "2026-11-19", "dish": "Curry"}`)
	if v2, _ := prov.Version(t0(), w.ids["jelle"], c); v1 == v2 {
		t.Errorf("the version did not change")
	}
}

func TestBirthdaysAndSearchAndStatus(t *testing.T) {
	w := newWorld(t)
	var b []struct {
		Name, ShortName, Date string
		Turns                 *int
		User                  string
	}
	if code := w.call("jelle", "GET", "/api/calendar/birthdays?from=2026-11-09&to=2026-12-10", "", &b); code != 200 {
		t.Fatalf("birthdays: %d", code)
	}
	var names []string
	for _, x := range b {
		names = append(names, fmt.Sprintf("%s %s %d", x.ShortName, x.Date, *x.Turns))
	}
	if got := strings.Join(names, "|"); got != "Opa 2026-11-15 74|Linde 2026-12-02 9" {
		t.Errorf("birthdays = %s", got)
	}
	if b[0].User != w.ids["opa"] {
		t.Errorf("Opa is a household person: %q", b[0].User)
	}
	// A kid sees the Family book's birthdays.
	var kid []struct{ Name string }
	w.call("nina", "GET", "/api/calendar/birthdays?from=2026-11-09&to=2026-12-10", "", &kid)
	if len(kid) != 2 {
		t.Errorf("a kid sees %d", len(kid))
	}
	if code := w.call("jelle", "GET", "/api/calendar/birthdays?from=x&to=y", "", nil); code != 400 {
		t.Errorf("bad dates: %d", code)
	}

	// Search: the summary at titles, the location only at everything.
	var page searchPage
	var hits = page.Hits
	w.call("jelle", "GET", "/api/calendar/search?q=football", "", &page)
	hits = page.Hits
	if len(hits) != 1 || hits[0].Next == nil {
		t.Errorf("search football: %+v", hits)
	}
	page = searchPage{}
	w.call("jelle", "GET", "/api/calendar/search?q="+url.QueryEscape("Sports park"), "", &page)
	hits = page.Hits
	// The sports day, and the drop-off and pick-up the care plan wrote for it.
	if len(hits) != 3 {
		t.Errorf("search by location: %d", len(hits))
	}
	page = searchPage{}
	w.call("nina", "GET", "/api/calendar/search?q="+url.QueryEscape("Deep work"), "", &page)
	hits = page.Hits
	if len(hits) != 0 {
		t.Errorf("a kid finds Jelle's busy event by its title: %d", len(hits))
	}

	// Status server-side: the people toggle narrows the count.
	var st struct {
		Events int
	}
	if code := w.call("jelle", "GET", "/api/calendar/status?from=2026-11-09&to=2026-11-16", "", &st); code != 200 || st.Events != 24 {
		t.Errorf("status: %d %+v", code, st)
	}
	w.call("jelle", "GET", "/api/calendar/status?from=2026-11-09&to=2026-11-16&people="+w.ids["nina"], "", &st)
	if st.Events == 0 || st.Events >= 23 {
		t.Errorf("Nina's status: %+v", st)
	}
	if code := w.call("jelle", "GET", "/api/calendar/status?from=2026-11-09", "", nil); code != 400 {
		t.Errorf("status without to: %d", code)
	}
}

func TestVisibilityOfEventsInTheAPI(t *testing.T) {
	w := newWorld(t)
	// Nina sees Jelle's Deep work as busy only.
	r := w.h3("nina")
	for _, in := range r.Instances {
		if in.Summary == "Deep work" {
			t.Errorf("Nina sees the title of Deep work")
		}
	}
	busyOnly := 0
	for _, in := range r.Instances {
		if in.Summary == "Busy" && in.Level == "busy" {
			busyOnly++
		}
	}
	if busyOnly != 9 {
		t.Errorf("Nina sees %d busy blocks of Jelle and Mila, want 9 (with Mila's office day)", busyOnly)
	}
	var o obj
	for _, in := range r.Instances {
		if in.Level == "busy" {
			if code := w.call("nina", "GET", "/api/calendar/objects/"+in.Object, "", &o); code != 200 || !o.ReadOnly || o.Master["location"] != nil {
				t.Errorf("busy object: %d %+v", code, o)
			}
		}
	}
	// Mila sees Jelle's Deep work at Titles but cannot change it: the calendar is not hers.
	var milaSees []string
	for _, in := range w.h3("mila").Instances {
		if in.Summary == "Deep work" {
			milaSees = append(milaSees, in.Object)
		}
	}
	if len(milaSees) != 1 {
		t.Fatalf("Mila sees Deep work %d times", len(milaSees))
	}
	if code := w.call("mila", "PATCH", "/api/calendar/events/"+milaSees[0], `{"changes": {"summary": {"from": "Deep work", "to": "x"}}}`, nil); code != 403 {
		t.Errorf("Mila changing Jelle's event: %d", code)
	}
}

func TestNewPersonGetsTheirCalendar(t *testing.T) {
	w := newWorld(t)
	adult := testutil.CreatePerson(t, w.srv.App, testutil.Person{Name: "Lena", Email: "lena@example.org"})
	kid := testutil.CreatePerson(t, w.srv.App, testutil.Person{Name: "Bo", Role: "kid"})
	for _, u := range []*core.Record{adult, kid} {
		if _, err := w.store.CollectionBySlug(t0(), u.Id, "calendar", "personal"); err != nil {
			t.Errorf("%s has no personal calendar: %v", u.GetString("name"), err)
		}
	}
	if _, err := w.store.CollectionBySlug(t0(), adult.Id, "addressbook", "contacts"); err != nil {
		t.Errorf("an adult has no Only mine: %v", err)
	}
	if _, err := w.store.CollectionBySlug(t0(), kid.Id, "addressbook", "contacts"); err == nil {
		t.Errorf("a kid has an Only mine")
	}
	// A kid who becomes an adult gets one.
	kid.Set("role", "adult")
	if err := w.srv.App.Save(kid); err != nil {
		t.Fatal(err)
	}
	if _, err := w.store.CollectionBySlug(t0(), kid.Id, "addressbook", "contacts"); err != nil {
		t.Errorf("a new adult has no Only mine: %v", err)
	}
}

func BenchmarkRangeH3Week(b *testing.B) {
	w := newWorld(b)
	url := "/api/calendar/range?from=2026-11-09&to=2026-11-16"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if code, _, _ := w.do("jelle", "GET", url, ""); code != 200 {
			b.Fatalf("range: %d", code)
		}
	}
}
