// @file notify_test.go
// @description Tests of new-mail notifications against the in-memory provider and a recording pusher: nothing on a first index, one notice with sender and subject for new mail, nothing for the account's own address, a muted or snoozed thread, an Updates mail or an old message, mail folded into one notice per window, the Home mailbox reaching every adult and personal mail only its owner (never a kid or a helper), and no e-mail fallback.
package mail

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/memsrc"
	"harbour/internal/push"
)

type told struct {
	user string
	n    push.Notification
}

type recPusher struct {
	mu  sync.Mutex
	got []told
}

func (r *recPusher) Notify(_ context.Context, user string, n push.Notification) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, told{user, n})
	return "push", nil
}

func (r *recPusher) all() []told {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]told(nil), r.got...)
}

func (r *recPusher) forUser(user string) []push.Notification {
	var out []push.Notification
	for _, t := range r.all() {
		if t.user == user {
			out = append(out, t.n)
		}
	}
	return out
}

func (h *harness) withPusher() *recPusher {
	rec := &recPusher{}
	h.svc.SetPush(rec)
	return rec
}

func (h *harness) waitTold(rec *recPusher, n int) {
	h.t.Helper()
	h.eventually(10*time.Second, "notices", func() bool { return len(rec.all()) >= n })
}

func TestNothingIsToldOnAFirstIndex(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	rec := h.withPusher()
	h.startWith("Plans", "Other")
	h.deliver(mailSpec{from: "koos@bakker.test", fromName: "Koos", subject: "Control", id: "control@x.test"})
	h.waitTold(rec, 1)
	got := rec.all()
	if len(got) != 1 || !strings.Contains(got[0].n.Title, "Control") {
		t.Fatalf("notices = %+v, want only the mail that came after the first index", got)
	}
}

func TestNewMailIsToldWithSenderAndSubject(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	rec := h.withPusher()
	h.startWith("Plans")
	h.deliver(mailSpec{from: "koos@bakker.test", fromName: "Koos", subject: "Car pool", id: "cp@x.test"})
	h.waitTold(rec, 1)
	got := rec.all()
	n := got[0].n
	th := h.threadBySubject("Car pool")
	if len(got) != 1 || got[0].user != h.jelle.Id || n.Kind != "mail" || n.Title != "Koos: Car pool" || n.Tag != "mail-"+h.acc.Id ||
		n.URL != "/mail/inbox/"+th.Id || !n.NoMail || n.Account != h.acc.Id || n.Hidden == nil || n.Hidden.Title != "New mail in jelle@mail.test" {
		t.Errorf("notice = %+v for %s", got, got[0].user)
	}
	if len(rec.forUser(h.mila.Id)) != 0 {
		t.Error("Jelle's own account told Mila")
	}
}

func TestMailThatIsNotWorthTellingIsNot(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	rec := h.withPusher()
	h.startWith("Plans", "Snoozed one")
	ctx, p := context.Background(), h.adminP()
	if _, err := h.svc.Mute(ctx, p, h.threadBySubject("Plans").Id, true); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(3 * time.Hour)
	if _, err := h.svc.Snooze(ctx, p, h.threadBySubject("Snoozed one").Id, &until); err != nil {
		t.Fatal(err)
	}
	h.deliver(mailSpec{from: "koos@bakker.test", subject: "Re: Plans", id: "plans2@x.test", inReplyTo: "Plans@x.test", refs: "Plans@x.test"})
	h.deliver(mailSpec{from: "koos@bakker.test", subject: "Re: Snoozed one", id: "sn2@x.test", inReplyTo: "Snoozedone@x.test", refs: "Snoozedone@x.test"})
	h.deliver(mailSpec{from: "jelle@mail.test", subject: "From myself", id: "me@x.test"})
	h.deliver(mailSpec{from: "noreply@shop.test", subject: "Your order", id: "order@x.test"})
	h.deliver(mailSpec{from: "koos@bakker.test", subject: "Ages ago", id: "old@x.test", date: time.Now().Add(-3 * time.Hour)})
	h.deliver(mailSpec{from: "koos@bakker.test", fromName: "Koos", subject: "Control", id: "control@x.test"})
	h.waitTold(rec, 1)
	h.waitIndexed(8)
	got := rec.all()
	if len(got) != 1 || !strings.Contains(got[0].n.Title, "Control") {
		for _, g := range got {
			t.Logf("told: %q", g.n.Title)
		}
		t.Fatalf("%d notices, want only the control", len(got))
	}
}

func TestMailInsideTheWindowIsFoldedIntoOneNotice(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	rec := h.withPusher()
	h.svc.notices.window = 500 * time.Millisecond
	h.startWith("Plans")
	h.deliver(mailSpec{from: "koos@bakker.test", fromName: "Koos", subject: "One", id: "1@x.test"})
	h.waitTold(rec, 1)
	h.deliver(mailSpec{from: "koos@bakker.test", fromName: "Koos", subject: "Two", id: "2@x.test"})
	h.deliver(mailSpec{from: "koos@bakker.test", fromName: "Koos", subject: "Three", id: "3@x.test"})
	h.waitTold(rec, 2)
	got := rec.all()
	if len(got) != 2 || got[1].n.Title != "3 new mails in jelle@mail.test" || got[1].n.Tag != got[0].n.Tag || got[1].n.URL != "/mail/inbox" || got[1].n.Hidden.Title != got[1].n.Title {
		t.Fatalf("notices = %+v", got)
	}
	time.Sleep(700 * time.Millisecond)
	if len(rec.all()) != 2 {
		t.Errorf("a third notice went out: %d", len(rec.all()))
	}
}

func TestHomeMailboxMailReachesEveryAdultOnly(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	rec := h.withPusher()
	homeBox := memsrc.New("home@mail.test", testPassword)
	h.svc.deps.Dial = memsrc.Dialers(h.box, homeBox)
	home := h.addAccount("", "home@mail.test", testPassword)
	h.startWith("Plans")
	h.eventually(10*time.Second, "the Home mailbox to sync", func() bool {
		f, err := h.app.FindFirstRecordByFilter("mail_folders", "account = {:a} && role = 'inbox'", map[string]any{"a": home.Id})
		return err == nil && !f.GetDateTime("lastSyncAt").IsZero()
	})
	homeBox.Deliver("INBOX", rawMail(mailSpec{from: "school@x.test", fromName: "School", to: "home@mail.test", subject: "Trip", id: "trip@x.test"}), mailsrc.Flags{})
	h.waitTold(rec, 2)
	h.deliver(mailSpec{from: "koos@bakker.test", fromName: "Koos", subject: "Private", id: "private@x.test"})
	h.waitTold(rec, 3)
	for _, kid := range []string{h.nina.Id} {
		if got := rec.forUser(kid); len(got) != 0 {
			t.Errorf("%s was told %+v", kid, got)
		}
	}
	if j, m := rec.forUser(h.jelle.Id), rec.forUser(h.mila.Id); len(j) != 2 || len(m) != 1 || m[0].Title != "School: Trip" || m[0].Account != home.Id {
		t.Errorf("Jelle %+v, Mila %+v", j, m)
	}
}
