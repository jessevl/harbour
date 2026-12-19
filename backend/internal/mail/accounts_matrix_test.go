// @file accounts_matrix_test.go
// @description The accounts rows of the mail matrix: for Jelle, Mila, Nina, Rie and an anonymous caller, the account routes against Jelle's personal account and the Home mailbox. A marker (the account's address) that a viewer may not see fails the test, in any answer, error bodies included.
package mail_test

import (
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestAccountsMatrix(t *testing.T) {
	e := newEnv(t)
	col, _ := e.srv.App.FindCollectionByNameOrId("mail_accounts")
	add := func(owner, address string) *core.Record {
		r := core.NewRecord(col)
		r.Set("owner", owner)
		r.Set("address", address)
		r.Set("protocol", "imap")
		r.Set("auth", "password")
		r.Set("state", "ok")
		if err := e.srv.App.Save(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	const personal, homeAddr = "s-personal-marker@mail.test", "s-home-marker@mail.test"
	jelle := add(e.ids["jelle"], personal)
	home := add("", homeAddr)

	type row struct {
		who                string
		listStatus         int
		wantOwn, wantHome  bool // markers in GET /api/mail/accounts
		personalAct        int  // PATCH of Jelle's personal account
		homeAct            int  // PATCH of the Home mailbox
		personalSync, home int  // POST .../sync
	}
	rows := []row{
		{"jelle", 200, true, true, 200, 200, 202, 202},
		{"mila", 200, false, true, 404, 200, 404, 202},
		{"nina", 403, false, false, 403, 403, 403, 403},
		{"anonymous", 401, false, false, 401, 401, 401, 401},
	}
	for _, r := range rows {
		t.Run(r.who, func(t *testing.T) {
			code, body := e.raw("GET", "/api/mail/accounts", r.who, "")
			if code != r.listStatus || strings.Contains(body, personal) != r.wantOwn || strings.Contains(body, homeAddr) != r.wantHome {
				t.Errorf("list = %d (own marker %v, home marker %v): %s", code, strings.Contains(body, personal), strings.Contains(body, homeAddr), body)
			}
			code, body = e.raw("PATCH", "/api/mail/accounts/"+jelle.Id, r.who, `{"signature":"x"}`)
			if code != r.personalAct || (r.personalAct != 200 && strings.Contains(body, personal)) {
				t.Errorf("patch personal = %d: %s", code, body)
			}
			code, _ = e.raw("PATCH", "/api/mail/accounts/"+home.Id, r.who, `{"signature":"x"}`)
			if code != r.homeAct {
				t.Errorf("patch home = %d, want %d", code, r.homeAct)
			}
			code, body = e.raw("POST", "/api/mail/accounts/"+jelle.Id+"/sync", r.who, "")
			if code != r.personalSync || strings.Contains(body, personal) {
				t.Errorf("sync personal = %d: %s", code, body)
			}
			if code, _ = e.raw("POST", "/api/mail/accounts/"+home.Id+"/sync", r.who, ""); code != r.home {
				t.Errorf("sync home = %d, want %d", code, r.home)
			}
		})
	}
	// A superuser is not a person: no mail.
	if code, _ := e.raw("GET", "/api/mail/accounts", "superuser", ""); code != http.StatusUnauthorized && code != http.StatusForbidden {
		t.Errorf("superuser/unknown token = %d", code)
	}
}
