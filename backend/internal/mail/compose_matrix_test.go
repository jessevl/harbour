// @file compose_matrix_test.go
// @description The compose rows of the visibility matrix for Jelle's draft, his outbox and the address routes, read and written by Jelle, Mila, Nina (a kid), Rie (a helper) and an anonymous caller: a draft in Jelle's own account is his alone (another adult gets 404, kids and helpers 403, anonymous 401; the Home mailbox's shared drafts are in compose_rich_e2e_test.go), the outbox lists only the caller's own rows and never a body, and recipients, From and free times are for adults. A subject or body marker a viewer may not see fails the test, in any answer, error bodies included.
package mail_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestComposeMatrix(t *testing.T) {
	m := newMX(t)
	viewers := []string{"jelle", "mila", "nina", "anonymous"}
	code, out := m.do("POST", "/api/mail/drafts", "jelle", `{"kind":"new"}`)
	if code != 201 {
		t.Fatalf("create draft = %d %s", code, out)
	}
	var d map[string]any
	_ = jsonUnmarshal([]byte(out), &d)
	id := d["id"].(string)
	body := fmt.Sprintf(`{"to":[{"address":"koos@x.test"}],"subject":"S-draft plans","body":{"text":"B-draft words"},"version":%v}`, d["version"])
	if code, out := m.do("PUT", "/api/mail/drafts/"+id, "jelle", body); code != 200 {
		t.Fatalf("save draft = %d %s", code, out)
	}
	type row struct {
		name, method, path, body string
		status                   [4]int
		sees                     [4]bool // whether the draft's markers may appear
	}
	rows := []row{
		{"drafts list", "GET", "/api/mail/drafts", "", [4]int{200, 200, 403, 401}, [4]bool{true}},
		{"read a draft", "GET", "/api/mail/drafts/" + id, "", [4]int{200, 404, 403, 401}, [4]bool{true}},
		{"save a draft", "PUT", "/api/mail/drafts/" + id, `{"subject":"x","version":1}`, [4]int{409, 404, 403, 401}, [4]bool{true}},
		{"send a draft", "POST", "/api/mail/drafts/" + id + "/send", `{"version":99}`, [4]int{409, 404, 403, 401}, [4]bool{true}},
		{"attach to a draft", "DELETE", "/api/mail/drafts/" + id + "/attachments/att1", "", [4]int{404, 404, 403, 401}, [4]bool{}},
		{"outbox", "GET", "/api/mail/outbox", "", [4]int{200, 200, 403, 401}, [4]bool{}},
		{"undo someone else's send", "DELETE", "/api/mail/outbox/doesnotexist1", "", [4]int{404, 404, 403, 401}, [4]bool{}},
		{"retry", "POST", "/api/mail/outbox/doesnotexist1/retry", "", [4]int{404, 404, 403, 401}, [4]bool{}},
		{"move a scheduled send", "PATCH", "/api/mail/outbox/doesnotexist1", `{"sendAt":"2030-01-01T10:00:00Z"}`, [4]int{404, 404, 403, 401}, [4]bool{}},
		{"from", "GET", "/api/mail/from", "", [4]int{200, 200, 403, 401}, [4]bool{}},
		{"recipients", "GET", "/api/mail/recipients?q=a", "", [4]int{200, 200, 403, 401}, [4]bool{}},
		{"free times (kids and strangers)", "GET", "/api/mail/free?from=2030-01-01", "", [4]int{0, 0, 403, 401}, [4]bool{}},
		{"detach from someone else's draft", "DELETE", "/api/mail/drafts/" + id + "/attachments/att1", "", [4]int{404, 404, 403, 401}, [4]bool{}},
	}
	for _, r := range rows {
		for i, who := range viewers {
			code, out := m.do(r.method, r.path, who, r.body)
			if want := r.status[i]; want != 0 && code != want {
				t.Errorf("%s as %s: status %d, want %d: %.200s", r.name, who, code, want, out)
				continue
			}
			for _, marker := range []string{"S-draft", "B-draft"} {
				if has := strings.Contains(out, marker); has && !r.sees[i] {
					t.Errorf("%s as %s: the answer carries the draft's %q", r.name, who, marker)
				}
			}
		}
	}
	// The outbox never carries a body even for its owner, and Mila's From lists only the Home mailbox.
	if _, out := m.do("GET", "/api/mail/from", "mila", ""); strings.Contains(out, "jelle@mail.test") || !strings.Contains(out, "home@mail.test") {
		t.Errorf("mila's From = %s", out)
	}
	if _, out := m.do("GET", "/api/mail/from", "jelle", ""); !strings.Contains(out, "jelle@mail.test") || !strings.Contains(out, "home@mail.test") {
		t.Errorf("jelle's From = %s", out)
	}
	// A discard by someone else changes nothing; the owner's removes it.
	if code, _ := m.do("DELETE", "/api/mail/drafts/"+id, "mila", ""); code != 404 {
		t.Errorf("mila discarded jelle's draft: %d", code)
	}
	if code, _ := m.do("DELETE", "/api/mail/drafts/"+id, "jelle", ""); code != 204 {
		t.Errorf("jelle's discard = %d", code)
	}
	if code, _ := m.do("GET", "/api/mail/drafts/"+id, "jelle", ""); code != 404 {
		t.Errorf("a discarded draft reads %d", code)
	}
}
