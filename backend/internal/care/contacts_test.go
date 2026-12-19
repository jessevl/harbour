// @file contacts_test.go
// @description Contacts as carers: GET /api/care/contacts lists the Family-book cards the care names with the address Harbour mails; a handoff may name a card of the Family book (by its bare UID) and refuses an id that is no card, a card in another form, or a kid.
package care_test

import "testing"

func TestContactsHoldingCareAreListed(t *testing.T) {
	w := newWorld(t)
	var got []struct{ ID, Name, Email string }
	w.expect(200, "jelle", "GET", "/api/care/contacts", "", &got)
	byName := map[string]string{}
	for _, c := range got {
		byName[c.Name] = c.Email
		if c.ID == "" {
			t.Errorf("a contact without an id: %+v", c)
		}
	}
	if byName["Oma Rie"] != "oma@verbeek.example" || byName["Opa Hans"] != "hans@verbeek.example" || len(got) != 2 {
		t.Errorf("contacts = %+v", got)
	}
	w.expect(200, "nina", "GET", "/api/care/contacts", "", nil)
	w.expect(401, "", "GET", "/api/care/contacts", "", nil)
}

func TestAHandoffMayNameAContactOfTheFamilyBook(t *testing.T) {
	w := newWorld(t)
	eva := "5f0b6c1e-0000-4000-8000-00000000d002" // the babysitter's card: in the Family book, no address
	handoff := func(by string) string {
		return jsonBody(t, obj{"date": "2026-11-20", "time": "16:00", "kind": "pick", "children": []string{w.ids["tim"]}, "by": by})
	}
	w.expect(201, "jelle", "POST", "/api/care/handoffs", handoff(eva), nil)
	w.expect(201, "jelle", "POST", "/api/care/handoffs", handoff(w.ids["opa"]), nil)
	w.expect(400, "jelle", "POST", "/api/care/handoffs", handoff("5f0b6c1e-0000-4000-8000-0000000000ff"), nil) // no such card
	w.expect(400, "jelle", "POST", "/api/care/handoffs", handoff("urn:uuid:"+eva), nil)                        // the bare UID is the id
	w.expect(400, "jelle", "POST", "/api/care/handoffs", handoff(w.ids["nina"]), nil)                          // a kid does not do hand-offs
	var got []struct{ ID, Name string }
	w.expect(200, "jelle", "GET", "/api/care/contacts", "", &got)
	found := false
	for _, c := range got {
		found = found || (c.ID == eva && c.Name == "Eva Smit")
	}
	if !found {
		t.Errorf("a contact who holds a handoff is not listed: %+v", got)
	}
}
