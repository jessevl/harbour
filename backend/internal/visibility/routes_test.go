// @file routes_test.go
// @description Tests of the /api/visibility endpoints through the router: who may read and change a collection's rules, the answer shape, the epoch, the defaults, and the "as each sees it" preview.
package visibility_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calstore"
	"harbour/internal/testutil"
	v "harbour/internal/visibility"
)

type rest struct {
	*world
	s      *testutil.Server
	tokens map[string]string
}

func newRest(t *testing.T) *rest {
	t.Helper()
	var store *calstore.Store
	var svc *v.Service
	s := testutil.NewServer(t, func(app *tests.TestApp) {
		store = calstore.New(app)
		svc = v.New(app, store)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			v.RegisterRoutes(se.Router, svc)
			return se.Next()
		})
	})
	w := &world{app: s.App, store: store, svc: svc}
	testutil.CreateHousehold(t, s.App)
	w.jelle = testutil.CreatePerson(t, s.App, testutil.Person{Name: "Jelle", Email: "jelle@example.org", Admin: true})
	w.mila = testutil.CreatePerson(t, s.App, testutil.Person{Name: "Mila", Email: "mila@example.org"})
	w.nina = testutil.CreatePerson(t, s.App, testutil.Person{Name: "Nina", Email: "nina@example.org", Role: "kid"})
	ctx := context.Background()
	if err := store.EnsureFamilySpace(ctx); err != nil {
		t.Fatal(err)
	}
	for _, u := range []*core.Record{w.jelle, w.mila, w.nina} {
		if err := store.EnsurePersonCollections(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	w.personal, _ = store.CollectionBySlug(ctx, w.jelle.Id, "calendar", "personal")
	w.family, _ = store.CollectionBySlug(ctx, "", "calendar", "family")
	w.book, _ = store.CollectionBySlug(ctx, "", "addressbook", "family-book")
	r := &rest{world: w, s: s, tokens: map[string]string{}}
	for name, u := range map[string]*core.Record{"jelle": w.jelle, "mila": w.mila, "nina": w.nina} {
		r.tokens[name] = testutil.Token(t, u)
	}
	return r
}

func (r *rest) do(method, url, who, body string) (int, map[string]any) {
	rec := r.s.Do(testutil.Request{Method: method, URL: url, Token: r.tokens[who], Body: body})
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestWhoMayReadAndChangeRules(t *testing.T) {
	r := newRest(t)
	url := "/api/visibility/collections/" + r.personal.ID
	for who, want := range map[string]int{"": http.StatusUnauthorized, "jelle": 200, "mila": 403, "nina": 403} {
		if code, _ := r.do("GET", url, who, ""); code != want {
			t.Errorf("GET as %q: %d, want %d", who, code, want)
		}
		if code, _ := r.do("PUT", url, who, `{"rules":[]}`); code != want {
			t.Errorf("PUT as %q: %d, want %d", who, code, want)
		}
	}
	famURL := "/api/visibility/collections/" + r.family.ID
	for who, want := range map[string]int{"jelle": 200, "mila": 200, "nina": 403} {
		if code, _ := r.do("GET", famURL, who, ""); code != want {
			t.Errorf("GET family as %q: %d, want %d", who, code, want)
		}
	}
	if code, _ := r.do("GET", "/api/visibility/collections/"+r.book.ID, "jelle", ""); code != 404 {
		t.Errorf("an address book has no visibility rules: %d", code)
	}
	if code, _ := r.do("GET", "/api/visibility/collections/nope", "jelle", ""); code != 404 {
		t.Errorf("unknown collection: %d", code)
	}
}

func TestPutRulesAnswersWithLevelsFromAndCap(t *testing.T) {
	r := newRest(t)
	url := "/api/visibility/collections/" + r.personal.ID
	code, out := r.do("GET", url, "jelle", "")
	if code != 200 {
		t.Fatal(code)
	}
	rows := rowsOf(out)
	if len(rows) != 3 || rows[0]["viewer"] != "user:"+r.mila.Id || rows[1]["viewer"] != "role:kid" {
		t.Fatalf("rows = %v", rows)
	}
	if rows[0]["level"] != "titles" || rows[0]["from"] != "default" || rows[0]["cap"] != "everything" || rows[0]["available"] != true {
		t.Errorf("Mila by default: %v", rows[0])
	}
	if rows[1]["level"] != "busy" || rows[1]["cap"] != "busy" || len(rows[1]["members"].([]any)) != 1 {
		t.Errorf("Kids by default: %v", rows[1])
	}
	if rows[2]["viewer"] != "family-page" || rows[2]["available"] != true || rows[2]["level"] != "titles" {
		t.Errorf("later row: %v", rows[2])
	}

	e0, _ := r.store.Collection(context.Background(), r.personal.ID)
	body := `{"leaveOut": true, "rules": [{"viewer": "user:` + r.mila.Id + `", "level": "busy-place"}, {"viewer": "role:kid", "level": "everything"}]}`
	code, out = r.do("PUT", url, "jelle", body)
	if code != 200 {
		t.Fatalf("PUT: %d %v", code, out)
	}
	rows = rowsOf(out)
	if rows[0]["level"] != "busy-place" || rows[0]["from"] != "rule" {
		t.Errorf("Mila after the rule: %v", rows[0])
	}
	if rows[1]["level"] != "busy" || rows[1]["from"] != "rule" || rows[1]["cap"] != "busy" {
		t.Errorf("a level above the cap is stored and applied capped: %v", rows[1])
	}
	if out["leaveOut"] != true {
		t.Error("leaveOut was not set")
	}
	e1, _ := r.store.Collection(context.Background(), r.personal.ID)
	if e1.RuleEpoch <= e0.RuleEpoch {
		t.Errorf("epoch %d -> %d", e0.RuleEpoch, e1.RuleEpoch)
	}
	// null removes a rule.
	code, out = r.do("PUT", url, "jelle", `{"rules": [{"viewer": "user:`+r.mila.Id+`", "level": null}]}`)
	if code != 200 || rowsOf(out)[0]["from"] != "default" {
		t.Errorf("removing a rule: %d %v", code, rowsOf(out)[0])
	}
	for _, bad := range []string{
		`{"rules": [{"viewer": "everyone", "level": "busy"}]}`,
		`{"rules": [{"viewer": "role:kid", "level": "most"}]}`,
		`{"rules": [{"viewer": "user:zzzzzzzzzzzzzzz", "level": "busy"}]}`,
	} {
		if code, _ := r.do("PUT", url, "jelle", bad); code != 400 {
			t.Errorf("%s: %d, want 400", bad, code)
		}
	}
}

func rowsOf(out map[string]any) []map[string]any {
	var rows []map[string]any
	for _, x := range out["viewers"].([]any) {
		rows = append(rows, x.(map[string]any))
	}
	return rows
}

func TestDefaultsRaiseTheEpochOfEveryOwnedCollection(t *testing.T) {
	r := newRest(t)
	code, out := r.do("GET", "/api/visibility/defaults", "jelle", "")
	if code != 200 || len(out["rules"].([]any)) != 0 {
		t.Fatalf("empty defaults: %d %v", code, out)
	}
	before, _ := r.store.Collection(context.Background(), r.personal.ID)
	code, out = r.do("PUT", "/api/visibility/defaults", "jelle", `{"rules": [{"viewer": "role:adult", "level": "everything"}]}`)
	rules := out["rules"].([]any)
	if code != 200 || len(rules) != 1 || rules[0].(map[string]any)["level"] != "everything" || rules[0].(map[string]any)["label"] != "Adults" {
		t.Fatalf("defaults: %d %v", code, out)
	}
	after, _ := r.store.Collection(context.Background(), r.personal.ID)
	if after.RuleEpoch <= before.RuleEpoch {
		t.Error("the defaults did not raise the epoch")
	}
	if code, _ := r.do("GET", "/api/visibility/defaults", "mila", ""); code != 200 {
		t.Error("Mila reads her own (empty) defaults")
	}
	if l := level(t, r.world, r.mila, r.personal); l != v.Everything {
		t.Errorf("Mila now sees %s", l)
	}
}

func TestPreviewShowsEachViewersRedactedDay(t *testing.T) {
	r := newRest(t)
	ctx := context.Background()
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:p1\r\nDTSTAMP:20261101T000000Z\r\n" +
		"DTSTART;TZID=Europe/Amsterdam:20261110T093000\r\nDTEND;TZID=Europe/Amsterdam:20261110T103000\r\n" +
		"SUMMARY:T-dentist\r\nLOCATION:L-clinic\r\nDESCRIPTION:N-teeth\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if _, err := r.store.Put(ctx, r.personal.ID, "p1.ics", []byte(ics), calstore.PutOptions{Via: "api"}); err != nil {
		t.Fatal(err)
	}
	url := "/api/visibility/preview?collection=" + r.personal.ID + "&date=2026-11-10&viewers=user:" + r.mila.Id + ",role:kid"
	rec := r.s.Do(testutil.Request{Method: "GET", URL: url, Token: r.tokens["jelle"]})
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var out struct {
		Date    string
		Columns []struct {
			Viewer    string
			Label     string
			Instances []map[string]any
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Columns) != 2 || out.Columns[0].Label != "Mila" || out.Columns[1].Label != "Kids" {
		t.Fatalf("columns = %+v", out.Columns)
	}
	mila, kids := out.Columns[0].Instances, out.Columns[1].Instances
	if len(mila) != 1 || mila[0]["summary"] != "T-dentist" || mila[0]["level"] != "titles" {
		t.Errorf("Mila (titles): %v", mila)
	}
	if loc, _ := mila[0]["location"].(string); loc != "out" { // titles includes the coarse place, never the real one
		t.Errorf("titles location = %q, want the coarse place \"out\"", loc)
	}
	if len(kids) != 1 || kids[0]["summary"] != "Busy" || !strings.HasPrefix(kids[0]["start"].(string), "2026-11-10T09:30") {
		t.Errorf("Kids (busy): %v", kids)
	}
	if strings.Contains(rec.Body.String(), "L-clinic") || strings.Contains(rec.Body.String(), "N-teeth") {
		t.Error("the preview leaked a location or notes")
	}
	for who, want := range map[string]int{"": 401, "mila": 403} {
		if c, _ := r.do("GET", url, who, ""); c != want {
			t.Errorf("preview as %q: %d, want %d", who, c, want)
		}
	}
	if c, _ := r.do("GET", "/api/visibility/preview?collection="+r.personal.ID+"&date=soon&viewers=role:kid", "jelle", ""); c != 400 {
		t.Errorf("bad date: %d", c)
	}
	exit := false
	for _, e := range v.Exits() {
		exit = exit || e == "GET /api/visibility/preview"
	}
	if !exit {
		t.Error("the preview did not declare itself as an exit")
	}
}
