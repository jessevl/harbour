// @file fields_test.go
// @description Tests that a refused field is named in the 400's data (data.<field>, the body's own key) so a form can mark it: the household, people, the password, the invitation, and first run, whose keys carry the part of the body ("admin.email", "household.timeZone", "people.1.role").
package household_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"harbour/internal/testutil"
)

// wantField checks a 400 that names the field.
func wantField(t *testing.T, what string, rec *httptest.ResponseRecorder, field string) {
	t.Helper()
	if rec.Code != http.StatusBadRequest {
		t.Errorf("%s: status %d, want 400: %s", what, rec.Code, rec.Body)
		return
	}
	data, _ := decode(t, rec)["data"].(map[string]any)
	if _, ok := data[field]; !ok || len(data) != 1 {
		t.Errorf("%s: data = %v, want only %q", what, data, field)
	}
}

func TestRefusalsNameTheField(t *testing.T) {
	f := newFixture(t)
	person := "/api/household/people/" + f.noSignIn.Id
	cases := []struct {
		what, method, url, body, field string
	}{
		{"household name", "PATCH", "/api/household", `{"name":" "}`, "name"},
		{"household zone", "PATCH", "/api/household", `{"timeZone":"Nowhere/Land"}`, "timeZone"},
		{"person name", "PATCH", person, `{"name":""}`, "name"},
		{"person initial", "PATCH", person, `{"initial":"ABCDE"}`, "initial"},
		{"person hue", "PATCH", person, `{"hue":"coral"}`, "hue"},
		{"person role", "PATCH", person, `{"role":"boss"}`, "role"},
		{"person birth date", "PATCH", person, `{"birthDate":"2023-13-01"}`, "birthDate"},
		{"new person name", "POST", "/api/household/people", `{"name":"","role":"kid"}`, "name"},
		{"new person role", "POST", "/api/household/people", `{"name":"Tim","role":"boss"}`, "role"},
		{"new person birth date", "POST", "/api/household/people", `{"name":"Tim","role":"kid","birthDate":"soon"}`, "birthDate"},
		{"wrong old password", "POST", "/api/account/password", `{"oldPassword":"wrong","password":"another long password"}`, "oldPassword"},
		{"short new password", "POST", "/api/account/password", `{"oldPassword":"` + testutil.Password + `","password":"short"}`, "password"},
	}
	for _, c := range cases {
		wantField(t, c.what, f.do(c.method, c.url, "admin", c.body), c.field)
	}

	token := invite(t, f, f.noSignIn.Id)
	accept := func(body string) *httptest.ResponseRecorder {
		return f.s.Do(testutil.Request{Method: "POST", URL: "/api/invitations/" + token + "/accept", Body: body})
	}
	wantField(t, "invitation e-mail", accept(`{"email":"pip","password":"a long enough one"}`), "email")
	wantField(t, "invitation password", accept(`{"email":"pip@example.com","password":"short"}`), "password")
}

func TestSetupNamesThePartOfTheBody(t *testing.T) {
	s := newServer(t)
	cases := map[string]struct{ body, field string }{
		"short password": {strings.Replace(setupBody, "correct horse battery", "short", 1), "admin.password"},
		"bad e-mail":     {strings.Replace(setupBody, "jelle@example.org", "not-an-email", 1), "admin.email"},
		"bad time zone":  {strings.Replace(setupBody, "Europe/Amsterdam", "Mars/Olympus", 1), "household.timeZone"},
		"no name":        {strings.Replace(setupBody, "The Verbeek home", "", 1), "household.name"},
		"no admin name":  {strings.Replace(setupBody, `"name": "Jelle"`, `"name": ""`, 1), "admin.name"},
		"bad role":       {strings.Replace(setupBody, `"name": "Pip", "role": "kid"`, `"name": "Pip", "role": "boss"`, 1), "people.2.role"},
		"bad birth date": {strings.Replace(setupBody, "2017-03-02", "2 March", 1), "people.1.birthDate"},
	}
	for what, c := range cases {
		wantField(t, what, s.Do(testutil.Request{Method: "POST", URL: "/api/setup", Body: c.body}), c.field)
	}
}
