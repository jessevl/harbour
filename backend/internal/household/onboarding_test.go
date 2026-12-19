// @file onboarding_test.go
// @description Tests PUT /api/me/onboarding: any signed-in person keeps their progress in users.preferences.onboarding next to what else is there, a bad step, status or oversized choices are 400, and nobody signed in is 401. An adult who gets a sign-in (first run, HARBOUR_ADMIN_*, Yard's claim, an invitation) starts with onboarding offered (welcome, in progress); kids do not, and progress already there is kept.
package household_test

import (
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/household"
	"harbour/internal/testutil"
)

// onboardingOf reads a person's stored onboarding progress, nil when there is none.
func onboardingOf(t *testing.T, app core.App, id string) map[string]any {
	t.Helper()
	rec, err := app.FindRecordById("users", id)
	if err != nil {
		t.Fatal(err)
	}
	var prefs map[string]any
	_ = rec.UnmarshalJSONField("preferences", &prefs)
	ob, _ := prefs["onboarding"].(map[string]any)
	return ob
}

func wantOffered(t *testing.T, app core.App, id, who string) {
	t.Helper()
	if ob := onboardingOf(t, app, id); ob["step"] != "welcome" || ob["status"] != "in-progress" {
		t.Errorf("%s: onboarding = %v, want welcome in progress", who, ob)
	}
}

func TestFirstRunOffersTheAdminOnboarding(t *testing.T) {
	s := newServer(t)
	rec := s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: setupBody})
	wantStatus(t, rec, http.StatusOK)
	record, _ := decode(t, rec)["record"].(map[string]any)
	id, _ := record["id"].(string)
	wantOffered(t, s.App, id, "the admin of first run")
	// The others listed at first run have no sign-in yet: their invitation offers it.
	people, err := s.App.FindAllRecords("users")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range people {
		if p.Id != id && onboardingOf(t, s.App, p.Id) != nil {
			t.Errorf("%s has onboarding before they can sign in", p.GetString("name"))
		}
	}
}

func TestOwnerFromTheEnvironmentIsOfferedOnboarding(t *testing.T) {
	s := newServer(t)
	owner, err := household.BootstrapOwner(s.App, "jelle@example.org", "correct horse battery", "Europe/Amsterdam")
	if err != nil {
		t.Fatal(err)
	}
	wantOffered(t, s.App, owner.Id, "the owner of HARBOUR_ADMIN_EMAIL")
}

func TestClaimOffersOnboarding(t *testing.T) {
	s := claimServer(t, claimToken)
	rec := postClaim(s, claimToken, claimBody)
	wantStatus(t, rec, http.StatusOK)
	_, token := claimURLToken(t, rec)
	rec = s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + token + "/accept", Body: `{"password":"correct horse battery"}`})
	wantStatus(t, rec, http.StatusOK)
	record, _ := decode(t, rec)["record"].(map[string]any)
	id, _ := record["id"].(string)
	wantOffered(t, s.App, id, "the admin of Yard's claim")
}

func TestInvitationOffersOnboardingToAdultsOnly(t *testing.T) {
	f := newFixture(t)
	tim := testutil.CreatePerson(t, f.s.App, testutil.Person{Name: "Tim", Hue: "green"})
	wantStatus(t, f.s.Do(testutil.Request{Method: "POST", URL: "/api/invitations/" + invite(t, f, tim.Id) + "/accept", Body: `{"email":"tim@example.com","password":"a long enough one"}`}), http.StatusOK)
	wantOffered(t, f.s.App, tim.Id, "an invited adult")

	// A kid is never invited and has nothing to bring in.
	wantStatus(t, f.do("POST", "/api/household/people/"+f.pip.Id+"/invitation", "admin", ""), http.StatusConflict)
	if ob := onboardingOf(t, f.s.App, f.pip.Id); ob != nil {
		t.Errorf("a kid got onboarding %v", ob)
	}

	// Progress already there is kept.
	lot := testutil.CreatePerson(t, f.s.App, testutil.Person{Name: "Lot", Hue: "teal"})
	lot.Set("preferences", map[string]any{"onboarding": map[string]any{"step": "done", "status": "done"}})
	if err := f.s.App.Save(lot); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, f.s.Do(testutil.Request{Method: "POST", URL: "/api/invitations/" + invite(t, f, lot.Id) + "/accept", Body: `{"email":"lot@example.com","password":"a long enough one"}`}), http.StatusOK)
	if ob := onboardingOf(t, f.s.App, lot.Id); ob["status"] != "done" {
		t.Errorf("kept progress = %v", ob)
	}
}

func TestOnboardingProgressIsStoredInPreferences(t *testing.T) {
	f := newFixture(t)
	// Something else in the preferences must survive.
	f.adult.Set("preferences", map[string]any{"theme": "dark"})
	if err := f.s.App.Save(f.adult); err != nil {
		t.Fatal(err)
	}
	rec := f.do(http.MethodPut, "/api/me/onboarding", "adult", `{"step":"calendar","choices":{"mail":"outlook","calendar":"same"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	got := decode(t, rec)
	if got["step"] != "calendar" || got["status"] != "in-progress" {
		t.Errorf("answer = %v", got)
	}
	cur, err := f.s.App.FindRecordById("users", f.adult.Id)
	if err != nil {
		t.Fatal(err)
	}
	var prefs map[string]any
	if err := cur.UnmarshalJSONField("preferences", &prefs); err != nil {
		t.Fatal(err)
	}
	ob, _ := prefs["onboarding"].(map[string]any)
	if prefs["theme"] != "dark" || ob["step"] != "calendar" {
		t.Errorf("preferences = %v", prefs)
	}
	// Later, then done.
	if rec := f.do(http.MethodPut, "/api/me/onboarding", "adult", `{"step":"contacts","status":"later"}`); rec.Code != http.StatusOK {
		t.Fatalf("later: %d %s", rec.Code, rec.Body)
	}
	if rec := f.do(http.MethodPut, "/api/me/onboarding", "kid", `{"step":"done","status":"done"}`); rec.Code != http.StatusOK {
		t.Fatalf("a kid keeps their own progress: %d %s", rec.Code, rec.Body)
	}
}

func TestOnboardingRefusesBadInput(t *testing.T) {
	f := newFixture(t)
	big := `{"step":"email","choices":{"x":"` + strings.Repeat("a", 3000) + `"}}`
	for name, body := range map[string]string{
		"no step":    `{}`,
		"bad step":   `{"step":"Drop Table"}`,
		"bad status": `{"step":"email","status":"maybe"}`,
		"too big":    big,
	} {
		if rec := f.do(http.MethodPut, "/api/me/onboarding", "adult", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, rec.Code)
		}
	}
	if rec := f.s.Do(testutil.Request{Method: http.MethodPut, URL: "/api/me/onboarding", Body: `{"step":"email"}`}); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d, want 401", rec.Code)
	}
}
