// @file routes_test.go
// @description Tests of POST /api/connect/ics and the feed's PATCH over HTTP: 201 with the connector after the first download, the link shown masked and never returned, 400 for a bad link or schedule, 422 for a link that is no calendar, 413 over 10 MiB, a family feed for adults only, 403 for kids and helpers, and Check now.
// Used by: go test.
package icsfeed_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/calstore"
	"harbour/internal/connectors"
	"harbour/internal/connectors/fakes"
	"harbour/internal/connectors/icsfeed"
	"harbour/internal/jobs"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

type renv struct {
	srv *testutil.Server
	set *fakes.Set
	tok map[string]string
}

func newRoutesEnv(t *testing.T) *renv {
	t.Helper()
	r := &renv{set: fakes.New(), tok: map[string]string{}}
	r.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		store := calstore.New(app)
		reg := connectors.New(app, store, visibility.New(app, store), connectors.Options{Transport: r.set.Transport()})
		reg.Register(icsfeed.New())
		jobs.New(app, 1)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			connectors.RegisterRoutes(se.Router, reg, func() string { return "" })
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, r.srv.App)
	store := calstore.New(r.srv.App)
	_ = store.EnsureFamilySpace(ctx)
	for name, p := range map[string]testutil.Person{
		"jelle": {Name: "Jelle", Email: "jelle@example.org", Admin: true},
		"nina":  {Name: "Nina", Email: "nina@example.org", Role: "kid"},
	} {
		u := testutil.CreatePerson(t, r.srv.App, p)
		_ = store.EnsurePersonCollections(ctx, u)
		r.tok[name] = testutil.Token(t, u)
	}
	return r
}

func (r *renv) do(method, url, who, body string) *httptest.ResponseRecorder {
	return r.srv.Do(testutil.Request{Method: method, URL: url, Token: r.tok[who], Body: body})
}

func TestConnectICSOverHTTP(t *testing.T) {
	r := newRoutesEnv(t)
	got := r.do("POST", "/api/connect/ics", "jelle", `{"url":"`+fakes.WorkFeedURL+`","for":"me"}`)
	if got.Code != http.StatusCreated {
		t.Fatalf("connect = %d %s", got.Code, got.Body)
	}
	if strings.Contains(got.Body.String(), "fake0000") {
		t.Error("the link was returned")
	}
	var v connectors.View
	if err := json.Unmarshal(got.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if v.Provider != "ics" || v.State != "ok" || v.Label != "Work" || v.Schedule.During != "workdays" || v.Feed == nil || v.Feed.LastStatus != 200 ||
		v.Permissions.Calendar != "read" || len(v.Collections) != 1 || v.Collections[0].Count != 7 {
		t.Errorf("connector = %+v", v)
	}
	// The same link twice is refused, not duplicated.
	if got := r.do("POST", "/api/connect/ics", "jelle", `{"url":"`+fakes.WorkFeedURL+`"}`); got.Code != http.StatusBadRequest {
		t.Errorf("the same link twice = %d", got.Code)
	}

	// Check now queues a check; the link can be replaced through PATCH.
	if got := r.do("POST", "/api/connectors/"+v.ID+"/sync", "jelle", ""); got.Code != http.StatusAccepted {
		t.Errorf("sync = %d", got.Code)
	}
	r.set.ICS.Set("https://other.fake.harbour.test/c.ics", feedText(event("z@t", "Elsewhere")))
	patch := r.do("PATCH", "/api/connectors/"+v.ID, "jelle", `{"url":"https://other.fake.harbour.test/c.ics","schedule":{"every":"1h","during":"always"}}`)
	if patch.Code != http.StatusOK {
		t.Fatalf("patch = %d %s", patch.Code, patch.Body)
	}
	var after connectors.View
	_ = json.Unmarshal(patch.Body.Bytes(), &after)
	if after.Collections[0].Count != 1 || after.Schedule.Every != "1h" || !strings.Contains(after.Feed.Display, "c.ics") {
		t.Errorf("after the new link = %+v", after)
	}
	// A link on a connector that is not a feed makes no sense for a PATCH with a bad link.
	if got := r.do("PATCH", "/api/connectors/"+v.ID, "jelle", `{"url":"http://nope"}`); got.Code != http.StatusBadRequest {
		t.Errorf("a bad new link = %d", got.Code)
	}
}

func TestConnectICSRefusals(t *testing.T) {
	r := newRoutesEnv(t)
	r.set.ICS.Set("https://page.fake.harbour.test/x", "<html></html>")
	r.set.ICS.Set("https://huge.fake.harbour.test/x.ics", feedText()+strings.Repeat("X-FILLER:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\r\n", 150000))
	for name, c := range map[string]struct {
		who, body string
		want      int
	}{
		"not a calendar": {"jelle", `{"url":"https://page.fake.harbour.test/x"}`, http.StatusUnprocessableEntity},
		"over 10 MiB":    {"jelle", `{"url":"https://huge.fake.harbour.test/x.ics"}`, http.StatusRequestEntityTooLarge},
		"http link":      {"jelle", `{"url":"http://page.fake.harbour.test/x"}`, http.StatusBadRequest},
		"no link":        {"jelle", `{}`, http.StatusBadRequest},
		"bad schedule":   {"jelle", `{"url":"` + fakes.WorkFeedURL + `","schedule":{"every":"1m","during":"always"}}`, http.StatusBadRequest},
		"a kid":          {"nina", `{"url":"` + fakes.WorkFeedURL + `"}`, http.StatusForbidden},
	} {
		if got := r.do("POST", "/api/connect/ics", c.who, c.body); got.Code != c.want {
			t.Errorf("%s: %d %s, want %d", name, got.Code, got.Body, c.want)
		}
	}
	if got := r.srv.Do(testutil.Request{Method: "POST", URL: "/api/connect/ics", Body: `{"url":"` + fakes.WorkFeedURL + `"}`}); got.Code != http.StatusUnauthorized {
		t.Errorf("anonymous = %d", got.Code)
	}
}

func TestFamilyFeedOverHTTP(t *testing.T) {
	r := newRoutesEnv(t)
	url := "https://school.fake.harbour.test/closed.ics"
	r.set.ICS.Set(url, feedText(event("closed@t", "School closed")))
	got := r.do("POST", "/api/connect/ics", "jelle", `{"url":"`+url+`","name":"School closed days","for":"family"}`)
	if got.Code != http.StatusCreated {
		t.Fatalf("family feed = %d %s", got.Code, got.Body)
	}
	var v connectors.View
	_ = json.Unmarshal(got.Body.Bytes(), &v)
	if v.Schedule.During != "always" || v.Label != "School closed days" {
		t.Errorf("family feed = %+v", v)
	}
	// It is on the buoy's list of an adult who did not add it, but a kid's list stays empty.
	if got := r.do("GET", "/api/sources/status", "nina", ""); !strings.Contains(got.Body.String(), `"sources":[]`) {
		t.Errorf("a kid's sources = %s", got.Body)
	}
}

func TestAnyAdultRemovesAFamilyFeedButNotAPersonalOne(t *testing.T) {
	r := newRoutesEnv(t)
	mila := testutil.CreatePerson(t, r.srv.App, testutil.Person{Name: "Mila", Email: "mila@example.org"})
	r.tok["mila"] = testutil.Token(t, mila)
	school := "https://school.fake.harbour.test/closed.ics"
	club := "https://club.fake.harbour.test/matches.ics"
	r.set.ICS.Set(school, feedText(event("closed@t", "School closed")))
	r.set.ICS.Set(club, feedText(event("m@t", "Match")))
	var fam, own connectors.View
	_ = json.Unmarshal(r.do("POST", "/api/connect/ics", "jelle", `{"url":"`+school+`","name":"School","for":"family"}`).Body.Bytes(), &fam)
	_ = json.Unmarshal(r.do("POST", "/api/connect/ics", "jelle", `{"url":"`+club+`","name":"Club","for":"me","work":false,"hue":"green"}`).Body.Bytes(), &own)
	if fam.Feed == nil || fam.Feed.For != "family" || own.Feed == nil || own.Feed.For != "me" || own.Feed.Work || own.Schedule.During != "always" {
		t.Errorf("feeds = %+v / %+v", fam.Feed, own.Feed)
	}
	if got := r.do("PATCH", "/api/connectors/"+own.ID, "jelle", `{"label":"Club fixtures"}`); got.Code != http.StatusOK {
		t.Fatalf("rename = %d %s", got.Code, got.Body)
	}
	var name string
	if err := r.srv.App.DB().NewQuery("SELECT name FROM dav_collections WHERE connector = {:c}").Bind(map[string]any{"c": own.ID}).Row(&name); err != nil || name != "Club fixtures" {
		t.Errorf("the feed's calendar is called %q (%v)", name, err)
	}
	if got := r.do("DELETE", "/api/connectors/"+own.ID, "mila", ""); got.Code != http.StatusForbidden {
		t.Errorf("removing another adult's personal feed = %d", got.Code)
	}
	if got := r.do("DELETE", "/api/connectors/"+fam.ID, "nina", ""); got.Code != http.StatusForbidden {
		t.Errorf("a kid removing a family feed = %d", got.Code)
	}
	if got := r.do("DELETE", "/api/connectors/"+fam.ID, "mila", ""); got.Code != http.StatusOK {
		t.Errorf("removing a family feed = %d %s", got.Code, got.Body)
	}
	if got := r.do("POST", "/api/connect/ics", "jelle", `{"url":"`+club+`x","hue":"mauve-ish"}`); got.Code != http.StatusBadRequest {
		t.Errorf("a bad hue = %d", got.Code)
	}
}
