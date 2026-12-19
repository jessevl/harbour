// @file invitations_test.go
// @description Tests invitations: the link, what is stored, one use, expiry, replacement, conflicts, and signing in afterwards.
package household_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/household"
	"harbour/internal/testutil"
)

// invite makes an invitation for the person without a sign-in and returns the token from the link.
func invite(t *testing.T, f *fixture, personID string) string {
	t.Helper()
	rec := f.do("POST", "/api/household/people/"+personID+"/invitation", "admin", "")
	wantStatus(t, rec, http.StatusOK)
	url, _ := decode(t, rec)["url"].(string)
	_, token, ok := strings.Cut(url, "/invite/")
	if !ok || token == "" {
		t.Fatalf("url = %q", url)
	}
	return token
}

func TestInvitationLinkAndStorage(t *testing.T) {
	f := newFixture(t)
	rec := f.s.Do(testutil.Request{Method: "POST", URL: "/api/household/people/" + f.noSignIn.Id + "/invitation", Token: f.tok["admin"], Headers: map[string]string{"X-Forwarded-Proto": "https"}})
	wantStatus(t, rec, http.StatusOK)
	out := decode(t, rec)
	url := out["url"].(string)
	if !strings.HasPrefix(url, "https://") || !strings.Contains(url, "/invite/") {
		t.Errorf("url = %s (the base is the request's host)", url)
	}
	token := url[strings.LastIndex(url, "/")+1:]
	if len(token) != 43 { // 32 bytes, unpadded base64url
		t.Errorf("token %q has %d characters, want 43", token, len(token))
	}
	exp, err := time.Parse(time.RFC3339, out["expiresAt"].(string))
	if err != nil || time.Until(exp) < 6*24*time.Hour+23*time.Hour || time.Until(exp) > 7*24*time.Hour+time.Minute {
		t.Errorf("expiresAt = %v (%v), want seven days", out["expiresAt"], err)
	}

	// Only the hash is stored, and the invitation names who invited.
	invs, _ := f.s.App.FindAllRecords("invitations")
	if len(invs) != 1 {
		t.Fatalf("%d invitations", len(invs))
	}
	inv := invs[0]
	if inv.GetString("tokenHash") != household.HashToken(token) || len(inv.GetString("tokenHash")) != 64 || strings.Contains(inv.GetString("tokenHash"), token) {
		t.Errorf("tokenHash = %q", inv.GetString("tokenHash"))
	}
	if inv.GetString("person") != f.noSignIn.Id || inv.GetString("invitedBy") != f.admin.Id || !inv.GetDateTime("usedAt").IsZero() {
		t.Errorf("invitation = %v", inv.FieldsData())
	}
}

func TestInvitationBaseURLComesFromConfigurationFirst(t *testing.T) {
	f := newFixture(t)
	rec := f.do("POST", "/api/household/people/"+f.noSignIn.Id+"/invitation", "admin", "")
	if url := decode(t, rec)["url"].(string); !strings.HasPrefix(url, "http://") {
		t.Errorf("url = %s", url)
	}
	h, _ := household.Get(f.s.App)
	h.Set("publicUrl", "https://home.example.org/")
	if err := f.s.App.Save(h); err != nil {
		t.Fatal(err)
	}
	rec = f.do("POST", "/api/household/people/"+f.noSignIn.Id+"/invitation", "admin", "")
	if url := decode(t, rec)["url"].(string); !strings.HasPrefix(url, "https://home.example.org/invite/") {
		t.Errorf("url = %s", url)
	}
}

func TestInvitationAuthorization(t *testing.T) {
	f := newFixture(t)
	url := "/api/household/people/" + f.noSignIn.Id + "/invitation"
	for _, who := range []string{"adult", "kid"} {
		wantStatus(t, f.do("POST", url, who, ""), http.StatusForbidden)
	}
	wantStatus(t, f.do("POST", url, "", ""), http.StatusUnauthorized)
	wantStatus(t, f.do("POST", "/api/household/people/"+f.kid.Id+"/invitation", "admin", ""), http.StatusConflict) // can sign in already
	wantStatus(t, f.do("POST", "/api/household/people/nope00000000000/invitation", "admin", ""), http.StatusNotFound)
}

func TestShowInvitation(t *testing.T) {
	f := newFixture(t)
	token := invite(t, f, f.noSignIn.Id)

	rec := f.s.Get("/api/invitations/"+token, "") // no sign-in needed
	wantStatus(t, rec, http.StatusOK)
	out := decode(t, rec)
	person, _ := out["person"].(map[string]any)
	if person["name"] != "Pip" || person["initial"] != "P" || person["hue"] != "pink" || len(person) != 3 {
		t.Errorf("person = %v", person)
	}
	if hh, _ := out["household"].(map[string]any); hh["name"] != "The Verbeek home" || len(hh) != 1 {
		t.Errorf("household = %v", hh)
	}
	if by, _ := out["invitedBy"].(map[string]any); by["name"] != "Jelle" || len(by) != 1 {
		t.Errorf("invitedBy = %v", by)
	}
	wantStatus(t, f.s.Get("/api/invitations/"+token+"x", ""), http.StatusNotFound)
	wantStatus(t, f.s.Get("/api/invitations/not-a-token", ""), http.StatusNotFound)
}

func TestAcceptInvitationSignsTheInvitedPersonIn(t *testing.T) {
	f := newFixture(t)
	token := invite(t, f, f.noSignIn.Id)

	rec := f.s.Do(testutil.Request{Method: "POST", URL: "/api/invitations/" + token + "/accept", Body: `{"email":"Pip@Example.com","password":"a long enough one"}`})
	wantStatus(t, rec, http.StatusOK)
	out := decode(t, rec)
	record, _ := out["record"].(map[string]any)
	tok, _ := out["token"].(string)
	if tok == "" || record["id"] != f.noSignIn.Id || record["email"] != "Pip@Example.com" || record["name"] != "Pip" {
		t.Fatalf("auth response = %v", out)
	}
	// The token works, the person is marked as able to sign in, and the password works with any case of the address.
	hh := decode(t, f.s.Get("/api/household", tok))
	signIns := 0
	for _, p := range hh["people"].([]any) {
		if p.(map[string]any)["hasSignIn"] == true {
			signIns++
		}
	}
	if signIns != 3 {
		t.Errorf("%d people can sign in, want 3", signIns)
	}
	wantStatus(t, f.s.Do(testutil.Request{Method: "POST", URL: "/api/collections/users/auth-with-password", Body: `{"identity":"pip@example.com","password":"a long enough one"}`}), http.StatusOK)

	// The link is good once.
	wantStatus(t, f.s.Get("/api/invitations/"+token, ""), http.StatusNotFound)
	wantStatus(t, f.s.Do(testutil.Request{Method: "POST", URL: "/api/invitations/" + token + "/accept", Body: `{"email":"other@example.com","password":"a long enough one"}`}), http.StatusNotFound)
	// And the person cannot be invited again, being able to sign in.
	wantStatus(t, f.do("POST", "/api/household/people/"+f.noSignIn.Id+"/invitation", "admin", ""), http.StatusConflict)
}

func TestAcceptInvitationRefusals(t *testing.T) {
	f := newFixture(t)
	token := invite(t, f, f.noSignIn.Id)
	accept := func(token, body string) int {
		return f.s.Do(testutil.Request{Method: "POST", URL: "/api/invitations/" + token + "/accept", Body: body}).Code
	}
	if got := accept(token, `{"email":"MILA@example.com","password":"a long enough one"}`); got != http.StatusConflict {
		t.Errorf("an address that belongs to someone else: %d", got)
	}
	for name, body := range map[string]string{
		"short password": `{"email":"pip@example.com","password":"short"}`,
		"bad e-mail":     `{"email":"pip","password":"a long enough one"}`,
		"display name":   `{"email":"Pip <pip@example.com>","password":"a long enough one"}`,
		"empty":          `{}`,
	} {
		if got := accept(token, body); got != http.StatusBadRequest {
			t.Errorf("%s: %d", name, got)
		}
	}
	// Nothing above used the invitation up.
	wantStatus(t, f.s.Get("/api/invitations/"+token, ""), http.StatusOK)
	if got := accept("unknown-token", `{"email":"pip@example.com","password":"a long enough one"}`); got != http.StatusNotFound {
		t.Errorf("unknown token: %d", got)
	}
}

func TestExpiredInvitationIsGone(t *testing.T) {
	f := newFixture(t)
	token := invite(t, f, f.noSignIn.Id)
	_, err := f.s.App.DB().NewQuery("UPDATE invitations SET expiresAt = {:t}").Bind(dbx.Params{"t": time.Now().Add(-time.Minute).UTC().Format("2006-01-02 15:04:05.000Z")}).Execute()
	if err != nil {
		t.Fatal(err)
	}
	wantStatus(t, f.s.Get("/api/invitations/"+token, ""), http.StatusNotFound)
	wantStatus(t, f.s.Do(testutil.Request{Method: "POST", URL: "/api/invitations/" + token + "/accept", Body: `{"email":"pip@example.com","password":"a long enough one"}`}), http.StatusNotFound)
	// A new invitation works again.
	fresh := invite(t, f, f.noSignIn.Id)
	wantStatus(t, f.s.Get("/api/invitations/"+fresh, ""), http.StatusOK)
}

func TestNewInvitationReplacesTheOldOne(t *testing.T) {
	f := newFixture(t)
	first := invite(t, f, f.noSignIn.Id)
	second := invite(t, f, f.noSignIn.Id)
	if first == second {
		t.Fatal("two invitations got one token")
	}
	wantStatus(t, f.s.Get("/api/invitations/"+first, ""), http.StatusNotFound)
	wantStatus(t, f.s.Get("/api/invitations/"+second, ""), http.StatusOK)
	if n, _ := f.s.App.CountRecords("invitations"); n != 1 {
		t.Errorf("%d invitations stored, want 1", n)
	}
}

func TestDeletingAPersonRemovesTheirInvitation(t *testing.T) {
	f := newFixture(t)
	token := invite(t, f, f.noSignIn.Id)
	wantStatus(t, f.do("DELETE", "/api/household/people/"+f.noSignIn.Id, "admin", ""), http.StatusNoContent)
	wantStatus(t, f.s.Get("/api/invitations/"+token, ""), http.StatusNotFound)
}

// A kid is a profile that never signs in: no invitation, no e-mail address, however it is asked.
func TestAKidNeverSignsIn(t *testing.T) {
	f := newFixture(t)
	kid := "/api/household/people/" + f.pip.Id

	// No invitation for a kid.
	rec := f.do("POST", kid+"/invitation", "admin", "")
	wantStatus(t, rec, http.StatusConflict)
	if n, _ := f.s.App.CountRecords("invitations"); n != 0 {
		t.Errorf("%d invitations exist for a kid", n)
	}

	// An invitation that somehow exists for a kid is not accepted either.
	inv := core.NewRecord(mustCollection(t, f.s.App, "invitations"))
	inv.Set("person", f.pip.Id)
	inv.Set("tokenHash", household.HashToken("forced"))
	inv.Set("expiresAt", time.Now().Add(time.Hour))
	if err := f.s.App.Save(inv); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, f.s.Do(testutil.Request{Method: "POST", URL: "/api/invitations/forced/accept", Body: `{"email":"tim@example.com","password":"a long enough one"}`}), http.StatusConflict)
	if r, _ := f.s.App.FindRecordById("users", f.pip.Id); r.Email() != "" {
		t.Errorf("the kid got the address %q", r.Email())
	}

	// A kid is added without an address, and never with one.
	wantStatus(t, f.do("POST", "/api/household/people", "admin", `{"name":"Lot","role":"kid","email":"lot@example.com"}`), http.StatusOK) // the field is not part of the body: ignored
	if _, err := household.AddPerson(f.s.App, household.NewPerson{Name: "Bo", Role: household.RoleKid, Email: "bo@example.com", Password: "a long enough one"}); err == nil {
		t.Error("AddPerson made a kid with an address")
	}

	// A record cannot carry both: a kid with an address is refused wherever it is saved.
	r, _ := f.s.App.FindRecordById("users", f.pip.Id)
	r.SetEmail("tim@example.com")
	r.SetPassword("a long enough one")
	if err := f.s.App.Save(r); err == nil {
		t.Error("a kid record with an e-mail address was saved")
	}

	// An adult who signs in does not become a kid.
	wantStatus(t, f.do("PATCH", "/api/household/people/"+f.adult.Id, "admin", `{"role":"kid"}`), http.StatusConflict)
}

func mustCollection(t *testing.T, app core.App, name string) *core.Collection {
	t.Helper()
	c, err := app.FindCollectionByNameOrId(name)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
