//go:build provider

// @file nightly_test.go
// @description The nightly test against a real Google test account (build tag `provider`): refresh, the calendar and contact lists, a full pull and an incremental one, and one event written, found by a pull and deleted again. It skips when HARBOUR_TEST_GOOGLE_REFRESH_TOKEN, HARBOUR_TEST_GOOGLE_CLIENT_ID or HARBOUR_TEST_GOOGLE_CLIENT_SECRET is unset, and nothing runs against a real account unless a person set those secrets for the nightly job.
// Used by: .github/workflows/nightly.yml (go test -tags provider -run TestGoogle ./internal/connectors/...).
package google_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/connectors"
	"harbour/internal/connectors/google"
	"harbour/internal/testutil"
	"harbour/internal/visibility"
)

func nightlyConn(t *testing.T) (*google.Provider, *connectors.Conn) {
	t.Helper()
	refresh, id, secret := os.Getenv("HARBOUR_TEST_GOOGLE_REFRESH_TOKEN"), os.Getenv("HARBOUR_TEST_GOOGLE_CLIENT_ID"), os.Getenv("HARBOUR_TEST_GOOGLE_CLIENT_SECRET")
	if refresh == "" || id == "" || secret == "" {
		t.Skip("HARBOUR_TEST_GOOGLE_REFRESH_TOKEN, _CLIENT_ID and _CLIENT_SECRET are not set")
	}
	app := testutil.NewApp(t)
	store := calstore.New(app)
	reg := connectors.New(app, store, visibility.New(app, store), connectors.Options{})
	if err := reg.SetApp("google", id, &secret, ""); err != nil {
		t.Fatal(err)
	}
	prov := google.New(app, reg, google.Options{})
	return prov, &connectors.Conn{ID: "nightly", Provider: "google", Account: "nightly", HTTP: reg.HTTPClient(), Now: time.Now, Tokens: &connectors.Tokens{Refresh: refresh}}
}

func TestGoogleNightlyCalendarAndContacts(t *testing.T) {
	prov, c := nightlyConn(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	remotes, err := prov.Collections(ctx, c)
	if err != nil {
		t.Fatalf("collections: %v", err)
	}
	var primary connectors.Remote
	books := 0
	for _, r := range remotes {
		if r.Kind == "calendar" && r.Primary {
			primary = r
		}
		if r.Kind == "addressbook" {
			books++
		}
	}
	if primary.ID == "" || books != 1 {
		t.Fatalf("collections = %+v", remotes)
	}
	full, err := prov.Pull(ctx, c, primary, "")
	if err != nil || full.Cursor == "" || !full.Full {
		t.Fatalf("full pull = %+v, %v", full, err)
	}
	if _, err := prov.Pull(ctx, c, primary, full.Cursor); err != nil {
		t.Fatalf("incremental pull: %v", err)
	}
	if _, err := prov.Pull(ctx, c, connectors.Remote{ID: "contacts", Kind: "addressbook"}, ""); err != nil {
		t.Fatalf("contacts pull: %v", err)
	}

	// One event written, found by the next pull, deleted again.
	uid := "harbour-nightly-" + time.Now().UTC().Format("20060102T150405") + "@harbour.test"
	start := time.Now().UTC().AddDate(0, 0, 30).Truncate(time.Hour)
	text := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Harbour nightly//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:" + time.Now().UTC().Format("20060102T150405Z") +
		"\r\nDTSTART:" + start.Format("20060102T150405Z") + "\r\nDTEND:" + start.Add(time.Hour).Format("20060102T150405Z") + "\r\nSUMMARY:Harbour nightly test\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	id, version, err := prov.Push(ctx, c, primary, connectors.PushOp{Kind: "create", Data: []byte(text)})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer func() {
		_, _, _ = prov.Push(ctx, c, primary, connectors.PushOp{Kind: "delete", RemoteID: id, IfVersion: version})
	}()
	next, err := prov.Pull(ctx, c, primary, full.Cursor)
	if err != nil {
		t.Fatalf("pull after the write: %v", err)
	}
	found := false
	for _, ch := range next.Changes {
		if ch.RemoteID == id && strings.Contains(string(ch.Data), "UID:"+uid) {
			found = true
		}
	}
	if !found {
		t.Errorf("the written event %s was not in the next pull (%d changes)", id, len(next.Changes))
	}
	if _, _, err := prov.Push(ctx, c, primary, connectors.PushOp{Kind: "delete", RemoteID: id, IfVersion: version}); err != nil {
		t.Errorf("delete: %v", err)
	}
}
