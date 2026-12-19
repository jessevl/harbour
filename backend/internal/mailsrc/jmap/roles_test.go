package jmap

import (
	"testing"

	"harbour/internal/mailsrc"
)

// A mailbox without a server role gets the role its name says (the names IMAP reads); the server's own roles win.
func TestRoleFallsBackToTheNameWhenTheServerHasNoRole(t *testing.T) {
	bare := []mailbox{{ID: "1", Name: "Inbox"}, {ID: "2", Name: "Verzonden"}, {ID: "3", Name: "Concepten"}, {ID: "4", Name: "Prullenbak"}, {ID: "5", Name: "Taxes"}, {ID: "6", Name: "Inbox", ParentID: "5"}}
	want := []string{mailsrc.RoleInbox, mailsrc.RoleSent, mailsrc.RoleDrafts, mailsrc.RoleTrash, "", ""}
	for i, m := range bare {
		if got := folderOf(bare, m).Role; got != want[i] {
			t.Errorf("%s: role %q, want %q", m.Name, got, want[i])
		}
	}
	mixed := []mailbox{{ID: "1", Name: "Outbox-sent", Role: "sent"}, {ID: "2", Name: "Sent"}}
	if got := folderOf(mixed, mixed[0]).Role; got != mailsrc.RoleSent {
		t.Errorf("server role = %q", got)
	}
	if got := folderOf(mixed, mixed[1]).Role; got != "" {
		t.Errorf("a second Sent got the role %q", got)
	}
}
