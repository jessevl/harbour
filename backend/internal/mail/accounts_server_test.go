// @file accounts_server_test.go
// @description a change of host, port, security or JMAP address needs the mailbox password typed again, so the stored one never reaches a new server, and it drops `lan` unless an admin sends it again.
// Used by: go test.
package mail_test

import (
	"testing"

	"harbour/internal/mailsrc/imap/imapfake"
)

func TestServerChangeNeedsThePasswordAgain(t *testing.T) {
	e := newEnv(t)
	_, home := e.create("jelle", map[string]any{"home": true})
	url := "/api/mail/accounts/" + home["id"].(string)
	other := imapfake.New(t, "jelle@harbour.test", unique)

	for name, body := range map[string]map[string]any{
		"host":     {"imap": map[string]any{"host": other.Host, "port": other.Port}},
		"port":     {"imap": map[string]any{"port": other.Port}},
		"security": {"imap": map[string]any{"security": "tls"}},
		"smtp":     {"smtp": map[string]any{"host": "smtp.attacker.example"}},
	} {
		// An adult who is not an admin, and an admin: neither may send the stored password to a new server.
		for _, who := range []string{"mila", "jelle"} {
			code, out := e.do("PATCH", url, who, body)
			fields, _ := obj(obj(out)["data"])["fields"].(map[string]any)
			if code != 400 || fields["password"] == nil {
				t.Errorf("%s by %s without a password = %d %v, want 400 on password", name, who, code, out)
			}
		}
	}
	if n := other.Logins(); n != 0 {
		t.Errorf("the second server saw %d sign-ins without a password", n)
	}
	rec, _ := e.srv.App.FindRecordById("mail_accounts", home["id"].(string))
	if rec.GetString("imapHost") != e.imap.Host || rec.GetInt("imapPort") != e.imap.Port {
		t.Errorf("the server changed to %s:%d", rec.GetString("imapHost"), rec.GetInt("imapPort"))
	}

	// With the password typed again the change goes through, and `lan` is off again unless the admin sends it.
	code, out := e.do("PATCH", url, "jelle", map[string]any{"password": unique, "lan": true, "imap": map[string]any{"host": other.Host, "port": other.Port}})
	if code != 200 || other.Logins() != 1 {
		t.Fatalf("with a password = %d %v, logins %d", code, out, other.Logins())
	}
	// The same server sent back whole is no change.
	same := map[string]any{"host": other.Host, "port": other.Port, "security": "none"}
	if code, out := e.do("PATCH", url, "mila", map[string]any{"imap": same}); code != 200 {
		t.Errorf("an unchanged server = %d %v", code, out)
	}
	// Dropping lan: change the server back with a password but without lan.
	code, out = e.do("PATCH", url, "jelle", map[string]any{"password": unique, "imap": map[string]any{"host": e.imap.Host, "port": e.imap.Port}})
	if code == 200 {
		t.Errorf("a server change without lan on loopback = %d %v, want the netguard refusal", code, out)
	}
}
