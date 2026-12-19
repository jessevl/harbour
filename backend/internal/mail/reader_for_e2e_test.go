// @file reader_for_e2e_test.go
// @description Who a finding is for, through the API: an event finding that names no one, in Jelle's own account, is offered and created as
// for Jelle; moved to the Home mailbox, the same finding is for no one.
package mail_test

import (
	"encoding/json"
	"testing"
)

// forOf is the people of an event as the API gives them.
func forOf(v any) []any {
	m, _ := v.(jm)
	f, _ := m["for"].([]any)
	return f
}

func TestEventFromOwnMailIsForTheReader(t *testing.T) {
	e := newE2E(t)
	party := e.threadOf("Idris turns 8!")
	pf := kindOf(e.findings(party, 1), "event")
	// The mail names no one: clear the stored "for" the extraction found (Nina). Undo reads the thread again, so again after it.
	clearFor := func() {
		rec, err := e.srv.App.FindRecordById("mail_findings", pf["id"].(string))
		if err != nil {
			t.Fatal(err)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(rec.GetString("payload")), &payload); err != nil {
			t.Fatal(err)
		}
		payload["event"].(jm)["for"] = []string{}
		rec.Set("payload", payload)
		if err := e.srv.App.Save(rec); err != nil {
			t.Fatal(err)
		}
	}
	clearFor()
	jelle, err := e.srv.App.FindAuthRecordByEmail("users", "jelle@harbour.test")
	if err != nil {
		t.Fatal(err)
	}
	thread, err := e.srv.App.FindRecordById("mail_threads", party)
	if err != nil {
		t.Fatal(err)
	}
	own, err := e.srv.App.FindRecordById("mail_accounts", thread.GetString("account"))
	if err != nil || own.GetString("owner") != jelle.Id {
		t.Fatalf("the party is not in Jelle's own account: %v %v", own, err)
	}

	// Offered: the card says it is for Jelle.
	if f := forOf(kindOf(e.findings(party, 1), "event")["event"]); len(f) != 1 || f[0] != jelle.Id {
		t.Errorf("offered for = %v, want [%s]", f, jelle.Id)
	}
	// Accepted: the event is for Jelle.
	acc := e.must("POST", "/api/mail/findings/"+pf["id"].(string)+"/accept", "{}")
	id := objectsOf(acc)[0]["id"].(string)
	_, o := e.object(id)
	if f := forOf(o["master"]); len(f) != 1 || f[0] != jelle.Id {
		t.Errorf("created for = %v, want [%s]", f, jelle.Id)
	}
	e.must("POST", "/api/mail/findings/"+pf["id"].(string)+"/undo", "")

	// The same thread in the Home mailbox: the household's mail, for no one until chosen.
	home, err := e.srv.App.FindFirstRecordByFilter("mail_accounts", "owner = ''")
	if err != nil {
		t.Fatal(err)
	}
	thread.Set("account", home.Id)
	if err := e.srv.App.Save(thread); err != nil {
		t.Fatal(err)
	}
	clearFor()
	if f := forOf(kindOf(e.findings(party, 1), "event")["event"]); len(f) != 0 {
		t.Errorf("Home mailbox offered for = %v, want none", f)
	}
	acc = e.must("POST", "/api/mail/findings/"+pf["id"].(string)+"/accept", "{}")
	_, o = e.object(objectsOf(acc)[0]["id"].(string))
	if f := forOf(o["master"]); len(f) != 0 {
		t.Errorf("Home mailbox created for = %v, want none", f)
	}
}
