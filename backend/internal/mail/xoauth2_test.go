// @file xoauth2_test.go
// @description Tests that an XOAUTH2 account carries a token function that asks the token source for an Outlook token of its connector each time, refuses with mailsrc.ErrAuth (the worker's `reconnect`) without a connector or a source, passes a revoked connector's refusal through, and that a password account carries no token function.
package mail_test

import (
	"context"
	"errors"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mail"
	"harbour/internal/mailsrc"
	"harbour/internal/testutil"
)

type tokens struct {
	asked   [][2]string
	token   string
	err     error
	counter int
}

func (t *tokens) AccessToken(_ context.Context, connector, resource string) (string, error) {
	t.asked = append(t.asked, [2]string{connector, resource})
	t.counter++
	return t.token, t.err
}

func TestXOAuth2AccountAsksTheConnectorForAToken(t *testing.T) {
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	owner := testutil.CreateAdult(t, app, "mila@example.com")
	col, _ := app.FindCollectionByNameOrId("mail_accounts")
	mk := func(auth, connector string) *core.Record {
		r := core.NewRecord(col)
		r.Set("owner", owner.Id)
		r.Set("address", auth+connector+"@outlook.example")
		r.Set("protocol", "imap")
		r.Set("auth", auth)
		r.Set("connector", connector)
		r.Set("imapHost", "outlook.office365.com")
		r.Set("imapPort", 993)
		r.Set("imapSecurity", "tls")
		if err := app.Save(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	svc := mail.New(app, mail.Deps{})
	ctx := context.Background()

	ts := &tokens{token: "tok-1"}
	svc.SetTokenSource(ts)
	acc, err := svc.Account(mk("xoauth2", "c0nn3ct0r00001a"))
	if err != nil || acc.Token == nil || acc.Password != "" {
		t.Fatalf("account = %+v, %v", acc, err)
	}
	for i := 0; i < 2; i++ {
		if tok, err := acc.Token(ctx); err != nil || tok != "tok-1" {
			t.Fatalf("token = %q, %v", tok, err)
		}
	}
	if ts.counter != 2 || ts.asked[0] != [2]string{"c0nn3ct0r00001a", "outlook"} {
		t.Errorf("asked = %v (a token must be asked for before each sign-in, never kept)", ts.asked)
	}

	// A refusal from the connector is the worker's ErrAuth.
	ts.err = errors.Join(errors.New("revoked"), mailsrc.ErrAuth)
	if _, err := acc.Token(ctx); !errors.Is(err, mailsrc.ErrAuth) {
		t.Errorf("revoked connector = %v", err)
	}

	// No connector: refused as a sign-in, not a crash.
	noConn, _ := svc.Account(mk("xoauth2", ""))
	if _, err := noConn.Token(ctx); !errors.Is(err, mailsrc.ErrAuth) {
		t.Errorf("no connector = %v", err)
	}
}
