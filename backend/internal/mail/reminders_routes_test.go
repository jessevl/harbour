// @file reminders_routes_test.go
// @description HTTP tests of the round-two reading endpoints against the in-memory provider: the reminder endpoints (set, list, replace, cancel, bounds, and only the account's people) and the body answer's `designed` flag with the dark theme's document.
package mail_test

import (
	"strings"
	"testing"
	"time"
)

func TestReminderEndpoints(t *testing.T) {
	r := newReadEnv(t, true)
	var thread string
	_ = r.srv.App.DB().NewQuery("SELECT thread FROM mail_messages WHERE subject = {:s}").Bind(map[string]any{"s": subjectNews}).Row(&thread)
	due := time.Now().Add(72 * time.Hour).Format(time.RFC3339)
	// Kids and guests are refused by household.Require; Mila has no part in Jelle's account.
	if rec := r.get("POST", "/api/mail/reminders", "mila", `{"thread":"`+thread+`","due":"`+due+`"}`); rec.Code != 404 && rec.Code != 403 {
		t.Errorf("Mila set a reminder on Jelle's thread: %d", rec.Code)
	}
	if rec := r.get("POST", "/api/mail/reminders", "jelle", `{"thread":"`+thread+`","due":"2020-01-01T00:00:00Z"}`); rec.Code != 400 {
		t.Errorf("a time in the past = %d", rec.Code)
	}
	rec := r.get("POST", "/api/mail/reminders", "jelle", `{"thread":"`+thread+`","due":"`+due+`"}`)
	if rec.Code != 201 {
		t.Fatalf("set: %d %s", rec.Code, rec.Body.String())
	}
	id, _ := decode(t, rec.Body.String())["id"].(string)
	list := r.get("GET", "/api/mail/reminders", "jelle", "")
	if list.Code != 200 || !strings.Contains(list.Body.String(), `"id":"`+id+`"`) {
		t.Fatalf("list: %d %s", list.Code, list.Body.String())
	}
	if other := r.get("GET", "/api/mail/reminders", "mila", ""); other.Code != 200 || strings.Contains(other.Body.String(), id) {
		t.Errorf("Mila sees Jelle's reminder: %d %s", other.Code, other.Body.String())
	}
	if rec := r.get("DELETE", "/api/mail/reminders/"+id, "mila", ""); rec.Code != 404 {
		t.Errorf("Mila cancelled Jelle's reminder: %d", rec.Code)
	}
	if rec := r.get("DELETE", "/api/mail/reminders/"+id, "jelle", ""); rec.Code != 204 {
		t.Errorf("cancel = %d", rec.Code)
	}
	if list := r.get("GET", "/api/mail/reminders", "jelle", ""); strings.Contains(list.Body.String(), id) {
		t.Errorf("a cancelled reminder is listed: %s", list.Body.String())
	}
}

func TestBodyIsDesignedAndInvertedInTheDarkTheme(t *testing.T) {
	r := newReadEnv(t, true)
	light, _ := r.body(subjectNews, "jelle", "?peek=1&theme=light")
	dark, _ := r.body(subjectNews, "jelle", "?peek=1&theme=dark")
	if light["designed"] != dark["designed"] {
		t.Errorf("designed differs by theme: %v and %v", light["designed"], dark["designed"])
	}
	doc := dark["html"].(string)
	inverted := strings.Contains(doc, "invert(1) hue-rotate(180deg)")
	if designed, _ := dark["designed"].(bool); designed != inverted {
		t.Errorf("designed %v but inverted %v", designed, inverted)
	}
	if strings.Contains(light["html"].(string), "invert(") {
		t.Error("the light document is inverted")
	}
}
