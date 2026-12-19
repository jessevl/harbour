// @file mail_discover_test.go
// @description Tests the fake discovery table: harbour.test has mail only, the fake provider fastmail.fake.harbour.test also has a CalDAV and CardDAV server, so onboarding's "Something else" can offer a calendar and contacts.
package seed_test

import (
	"context"
	"testing"

	"harbour/internal/seed"
)

func TestFakeProviderHasADAVServer(t *testing.T) {
	table := seed.MailDiscover()
	plain, err := table.Discover(context.Background(), "mila@harbour.test")
	if err != nil || plain.DAV.Found() {
		t.Fatalf("harbour.test = %+v, %v; want mail only", plain, err)
	}
	found, err := table.Discover(context.Background(), "mila@"+seed.FastmailDomain)
	if err != nil {
		t.Fatal(err)
	}
	if found.DAV.CalDAV != seed.FakeDAVURL || found.DAV.CardDAV != seed.FakeDAVURL || found.Provider != "fastmail" || found.Address != "mila@"+seed.FastmailDomain {
		t.Fatalf("fastmail = %+v", found)
	}
}
