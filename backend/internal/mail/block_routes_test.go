// @file block_routes_test.go
// @description HTTP test of Block sender (POST /api/mail/threads/{id}/block): the answer carries the thread and the rule `to` spam; another adult's thread is not found and a kid has no mail.
package mail_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestBlockRoute(t *testing.T) {
	m := newMX(t)
	code, out := m.do("POST", "/api/mail/threads/"+m.thrPersonal+"/block", "jelle", `{}`)
	if code != http.StatusOK || !strings.Contains(out, `"rule":{`) || !strings.Contains(out, `"to":"spam"`) || !strings.Contains(out, `"thread":{`) {
		t.Fatalf("%d %s", code, out)
	}
	if code, _ := m.do("POST", "/api/mail/threads/"+m.thrPersonal+"/block", "mila", `{}`); code != http.StatusNotFound {
		t.Errorf("Mila: %d", code)
	}
	if code, _ := m.do("POST", "/api/mail/threads/"+m.thrPersonal+"/block", "nina", `{}`); code != http.StatusForbidden {
		t.Errorf("a kid: %d", code)
	}
}
