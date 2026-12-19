// @file saved_routes_test.go
// @description HTTP tests of saved searches and saved replies: a person pins a search (named after it when no name is given; the same search twice gives the same pin) and only they see and unpin it; a saved reply is a person's own or shared, its body is reduced to the compose set, another adult sees and edits a shared one but not someone's own, and kids and helpers have none of it.
package mail_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestSavedSearchRoutes(t *testing.T) {
	m := newMX(t)
	code, out := m.do("POST", "/api/mail/searches", "jelle", `{"query":"from:zoe@school.test is:unread"}`)
	if code != http.StatusCreated || !strings.Contains(out, `"name":"from:zoe@school.test is:unread"`) {
		t.Fatalf("%d %s", code, out)
	}
	var pin struct{ ID string }
	_ = json.Unmarshal([]byte(out), &pin)
	if code, again := m.do("POST", "/api/mail/searches", "jelle", `{"query":"from:zoe@school.test is:unread"}`); code != http.StatusOK || !strings.Contains(again, pin.ID) {
		t.Errorf("the same search again: %d %s", code, again)
	}
	if code, out = m.do("POST", "/api/mail/searches", "jelle", `{"query":"in:inbox","name":"Home inbox","account":"`+m.accHome+`"}`); code != http.StatusCreated {
		t.Errorf("with an account: %d %s", code, out)
	}
	for _, bad := range []string{`{"query":"  "}`, `{"query":"x","account":"nope"}`, `{"query":"` + strings.Repeat("a", 501) + `"}`} {
		if code, _ := m.do("POST", "/api/mail/searches", "jelle", bad); code != http.StatusBadRequest && code != http.StatusNotFound {
			t.Errorf("%s: %d", bad, code)
		}
	}
	if code, out = m.do("GET", "/api/mail/searches", "jelle", ""); code != 200 || strings.Count(out, `"id"`) != 2 || strings.Index(out, "is:unread") > strings.Index(out, "Home inbox") {
		t.Errorf("Jelle's pins: %d %s", code, out)
	}
	if code, out = m.do("GET", "/api/mail/searches", "mila", ""); code != 200 || out != "[]" {
		t.Errorf("Mila sees: %d %s", code, out)
	}
	if code, _ = m.do("DELETE", "/api/mail/searches/"+pin.ID, "mila", ""); code != http.StatusNotFound {
		t.Errorf("Mila unpinned Jelle's search: %d", code)
	}
	if code, _ = m.do("DELETE", "/api/mail/searches/"+pin.ID, "jelle", ""); code != http.StatusNoContent {
		t.Errorf("unpin: %d", code)
	}
	for _, who := range []string{"nina"} {
		if code, _ := m.do("GET", "/api/mail/searches", who, ""); code != http.StatusForbidden {
			t.Errorf("%s: %d", who, code)
		}
	}
}

func TestSavedReplyRoutes(t *testing.T) {
	m := newMX(t)
	code, out := m.do("POST", "/api/mail/replies", "jelle", `{"name":"Thanks","body":{"html":"<p><strong>Thanks!</strong> See you <script>x()</script>soon.</p>"}}`)
	if code != http.StatusCreated || !strings.Contains(out, `"shared":false`) || !strings.Contains(out, `<strong>Thanks!</strong>`) || strings.Contains(out, "script") || !strings.Contains(out, `"text":"Thanks! See you soon."`) {
		t.Fatalf("%d %s", code, out)
	}
	var own struct{ ID string }
	_ = json.Unmarshal([]byte(out), &own)
	code, out = m.do("POST", "/api/mail/replies", "jelle", `{"name":"Our address","shared":true,"body":{"text":"Dorpsstraat 1\nAmsterdam"}}`)
	if code != http.StatusCreated || !strings.Contains(out, `"shared":true`) {
		t.Fatalf("shared: %d %s", code, out)
	}
	var shared struct{ ID string }
	_ = json.Unmarshal([]byte(out), &shared)
	for _, bad := range []string{`{"name":"x","body":{"html":"<p> </p>"}}`, `{"name":"","body":{"text":"x"}}`, `{"body":{"text":"x"}}`} {
		if code, _ := m.do("POST", "/api/mail/replies", "jelle", bad); code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
	// Jelle's list: his own first, then the shared one.
	if code, out = m.do("GET", "/api/mail/replies", "jelle", ""); code != 200 || strings.Index(out, own.ID) > strings.Index(out, shared.ID) {
		t.Errorf("Jelle's list: %d %s", code, out)
	}
	// Mila sees and edits the shared one, not Jelle's own.
	if code, out = m.do("GET", "/api/mail/replies", "mila", ""); code != 200 || strings.Contains(out, own.ID) || !strings.Contains(out, shared.ID) {
		t.Errorf("Mila's list: %d %s", code, out)
	}
	if code, out = m.do("PATCH", "/api/mail/replies/"+shared.ID, "mila", `{"body":{"html":"<p>Dorpsstraat 2</p>"}}`); code != 200 || !strings.Contains(out, "Dorpsstraat 2") {
		t.Errorf("Mila edits the shared one: %d %s", code, out)
	}
	if code, _ = m.do("PATCH", "/api/mail/replies/"+own.ID, "mila", `{"name":"Mine"}`); code != http.StatusNotFound {
		t.Errorf("Mila edited Jelle's own: %d", code)
	}
	if code, _ = m.do("DELETE", "/api/mail/replies/"+own.ID, "mila", ""); code != http.StatusNotFound {
		t.Errorf("Mila deleted Jelle's own: %d", code)
	}
	// Jelle shares his own: Mila sees it then.
	if code, _ = m.do("PATCH", "/api/mail/replies/"+own.ID, "jelle", `{"shared":true}`); code != 200 {
		t.Errorf("share: %d", code)
	}
	if _, out = m.do("GET", "/api/mail/replies", "mila", ""); !strings.Contains(out, own.ID) {
		t.Errorf("Mila does not see the reply Jelle shared: %s", out)
	}
	if code, _ = m.do("DELETE", "/api/mail/replies/"+shared.ID, "mila", ""); code != http.StatusNoContent {
		t.Errorf("Mila deletes a shared one: %d", code)
	}
	for _, who := range []string{"nina"} {
		if code, _ := m.do("GET", "/api/mail/replies", who, ""); code != http.StatusForbidden {
			t.Errorf("%s: %d", who, code)
		}
	}
}
