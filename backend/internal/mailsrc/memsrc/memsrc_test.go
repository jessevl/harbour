// @file memsrc_test.go
// @description Tests what is the in-memory provider's own: signing in by address and password, a provider that is down, and the broken parts tests ask for (a failing folder, a dropped or refused watch). Its Source and Sender behaviour is tested by the shared suite in suite_test.go.
package memsrc

import (
	"context"
	"errors"
	"testing"
	"time"

	"harbour/internal/mailsrc"
)

func TestDialersSignIn(t *testing.T) {
	b := New("jelle@harbour.test", "pw")
	d := Dialers(b)
	ctx := context.Background()
	if _, err := d.IMAP(ctx, mailsrc.Account{Address: "jelle@harbour.test", Password: "nope"}); !errors.Is(err, mailsrc.ErrAuth) {
		t.Errorf("wrong password: %v", err)
	}
	if _, err := d.SMTP(ctx, mailsrc.Account{Address: "someone@else.test", Password: "pw"}); !errors.Is(err, mailsrc.ErrAuth) {
		t.Errorf("unknown account: %v", err)
	}
	b.SetFailing(mailsrc.ErrConnect)
	if _, err := d.IMAP(ctx, mailsrc.Account{Address: "jelle@harbour.test", Password: "pw"}); !errors.Is(err, mailsrc.ErrConnect) {
		t.Errorf("failing provider: %v", err)
	}
}

func TestBrokenPartsOfABox(t *testing.T) {
	b := New("jelle@harbour.test", "pw")
	ctx := context.Background()
	src, err := Dialers(b).IMAP(ctx, mailsrc.Account{Address: "jelle@harbour.test", Password: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	archive := mailsrc.Folder{Path: "Archive"}
	b.FailFolder("Archive", mailsrc.ErrProtocol)
	if _, err := src.Sync(ctx, archive, mailsrc.SyncState{}, time.Time{}, 0); !errors.Is(err, mailsrc.ErrProtocol) {
		t.Errorf("failing folder: %v", err)
	}
	if _, err := src.Sync(ctx, mailsrc.Folder{Path: "INBOX"}, mailsrc.SyncState{}, time.Time{}, 0); err != nil {
		t.Errorf("the other folders still sync: %v", err)
	}
	b.FailFolder("Archive", nil)
	if _, err := src.Sync(ctx, archive, mailsrc.SyncState{}, time.Time{}, 0); err != nil || b.Syncs("Archive") != 2 {
		t.Errorf("after FailFolder(nil): %v, %d syncs", err, b.Syncs("Archive"))
	}

	done := make(chan error, 1)
	go func() { done <- src.Watch(ctx, mailsrc.Folder{Path: "INBOX"}, func() {}) }()
	for b.Watching() == 0 {
		time.Sleep(time.Millisecond)
	}
	b.DropWatches(mailsrc.ErrConnect)
	if err := <-done; !errors.Is(err, mailsrc.ErrConnect) {
		t.Errorf("dropped watch: %v", err)
	}
	b.FailWatch(mailsrc.ErrConnect)
	if err := src.Watch(ctx, mailsrc.Folder{Path: "INBOX"}, func() {}); !errors.Is(err, mailsrc.ErrConnect) {
		t.Errorf("failing watch: %v", err)
	}
}
