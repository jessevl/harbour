//go:build provider

// @file nightly_test.go
// @description The nightly test against a real iCloud test account (build tag `provider`): discovery through Apple's hosts, the calendar and book lists (no Reminders list among them), a full pull with sync-collection and an incremental one, and one event written, found and deleted. It skips when HARBOUR_TEST_ICLOUD_ID or HARBOUR_TEST_ICLOUD_APP_PASSWORD is unset, and nothing runs against a real account unless a person set those secrets for the nightly job.
// Used by: .github/workflows/nightly.yml (go test -tags provider -run TestICloud ./internal/connectors/...).
package icloud_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"harbour/internal/connectors"
	"harbour/internal/connectors/icloud"
	"harbour/internal/netguard"
)

func TestICloudNightly(t *testing.T) {
	user, pass := os.Getenv("HARBOUR_TEST_ICLOUD_ID"), os.Getenv("HARBOUR_TEST_ICLOUD_APP_PASSWORD")
	if user == "" || pass == "" {
		t.Skip("HARBOUR_TEST_ICLOUD_ID and HARBOUR_TEST_ICLOUD_APP_PASSWORD are not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	prov := icloud.New("icloud")
	c := &connectors.Conn{ID: "nightly", Provider: "icloud", Account: user, HTTP: netguard.NewClient(netguard.Options{Timeout: 30 * time.Second}), Now: time.Now,
		Tokens: &connectors.Tokens{Password: pass, Extra: map[string]string{"caldav": icloud.CalDAVBase, "carddav": icloud.CardDAVBase}}}
	remotes, err := prov.Collections(ctx, c)
	if err != nil {
		t.Fatalf("collections: %v", err)
	}
	var cal connectors.Remote
	for _, r := range remotes {
		if r.Kind == "calendar" && cal.ID == "" {
			cal = r
		}
		if strings.EqualFold(r.Name, "reminders") {
			t.Errorf("a Reminders list is offered: %+v", r)
		}
	}
	if cal.ID == "" {
		t.Fatalf("no calendar: %+v", remotes)
	}
	full, err := prov.Pull(ctx, c, cal, "")
	if err != nil || full.Cursor == "" || !full.Full {
		t.Fatalf("full pull = %+v, %v", full, err)
	}
	if _, err := prov.Pull(ctx, c, cal, full.Cursor); err != nil {
		t.Fatalf("incremental pull: %v", err)
	}

	uid := "harbour-nightly-" + time.Now().UTC().Format("20060102T150405") + "@harbour.test"
	start := time.Now().UTC().AddDate(0, 0, 30).Truncate(time.Hour)
	text := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Harbour nightly//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:" + time.Now().UTC().Format("20060102T150405Z") +
		"\r\nDTSTART:" + start.Format("20060102T150405Z") + "\r\nDTEND:" + start.Add(time.Hour).Format("20060102T150405Z") + "\r\nSUMMARY:Harbour nightly test\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	id, version, err := prov.Push(ctx, c, cal, connectors.PushOp{Kind: "create", Data: []byte(text)})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer func() {
		_, _, _ = prov.Push(ctx, c, cal, connectors.PushOp{Kind: "delete", RemoteID: id, IfVersion: version})
	}()
	next, err := prov.Pull(ctx, c, cal, full.Cursor)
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
	if _, _, err := prov.Push(ctx, c, cal, connectors.PushOp{Kind: "delete", RemoteID: id, IfVersion: version}); err != nil {
		t.Errorf("delete: %v", err)
	}
}
