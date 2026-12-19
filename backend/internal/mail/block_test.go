// @file block_test.go
// @description Tests Block sender against the in-memory provider: the thread moves to Spam at the provider and a rule `from` the sender `to` spam comes first in the caller's list; a later mail from the sender goes to Spam as it arrives, and deleting the rule unblocks; a second block reuses the rule; an address that did not write in the thread, the account's own address and another person's thread are refused; a refused move makes no rule; a rule's `to` is checked;.
package mail

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBlockSenderMovesTheThreadAndMakesARule(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	ctx, p := context.Background(), h.adminP()
	h.startWith("Cheap pills", "Plans")
	th := h.threadBySubject("Cheap pills")
	res, err := h.svc.BlockSender(ctx, p, th.Id, "CheapPills@x.test")
	if err != nil {
		t.Fatal(err)
	}
	if res.Thread.Inbox || h.box.Count("Junk") != 1 || h.box.Count("INBOX") != 1 {
		t.Fatalf("thread inbox %v, provider junk %d inbox %d", res.Thread.Inbox, h.box.Count("Junk"), h.box.Count("INBOX"))
	}
	r := res.Rule
	if r.Name != "Block cheappills@x.test" || r.Action.To != "spam" || r.Action.Chip != "" || len(r.Match.From) != 1 || r.Match.From[0] != "cheappills@x.test" || r.Account != "" || r.Owner != h.jelle.Id {
		t.Fatalf("rule = %+v", r)
	}
	rules, _ := h.svc.ListRules(p)
	if rules[0].ID != r.ID {
		t.Errorf("the block is not first: %+v", rules)
	}
	// A second block of the same sender reuses the rule.
	if again, err := h.svc.BlockSender(ctx, p, th.Id, ""); err != nil || again.Rule.ID != r.ID {
		t.Errorf("second block: %+v %v", again.Rule, err)
	}
	if n, _ := h.svc.ListRules(p); len(n) != len(rules) {
		t.Errorf("a second block made another rule: %d, was %d", len(n), len(rules))
	}

	// New mail from the sender goes to Spam as it arrives.
	h.deliver(mailSpec{from: "cheappills@x.test", subject: "More pills", id: "more@x.test"})
	h.svc.SyncNow(h.acc.Id)
	h.eventually(3*time.Second, "the new mail to go to Spam", func() bool { return h.box.Count("Junk") == 2 })

	// Deleting the rule unblocks: the next mail stays in the Inbox.
	if err := h.svc.DeleteRule(ctx, p, r.ID); err != nil {
		t.Fatal(err)
	}
	h.deliver(mailSpec{from: "cheappills@x.test", subject: "Still pills", id: "still@x.test"})
	h.svc.SyncNow(h.acc.Id)
	h.eventually(3*time.Second, "the mail after unblocking", func() bool {
		n := 0
		_ = h.app.DB().NewQuery("SELECT COUNT(*) FROM mail_messages WHERE subject = 'Still pills'").Row(&n)
		return n == 1
	})
	h.svc.SyncNow(h.acc.Id) // a move by a rule would show in the sync after the one that indexed it
	time.Sleep(100 * time.Millisecond)
	if h.box.Count("Junk") != 2 || h.box.Count("INBOX") != 2 {
		t.Errorf("after unblocking: junk %d inbox %d", h.box.Count("Junk"), h.box.Count("INBOX"))
	}
}

func TestBlockSenderRefusals(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	ctx, p := context.Background(), h.adminP()
	h.startWith("Plans")
	th := h.threadBySubject("Plans")
	var fe *FieldError
	if _, err := h.svc.BlockSender(ctx, p, th.Id, "someone@else.test"); !errors.As(err, &fe) {
		t.Errorf("an address that did not write: %v", err)
	}
	if _, err := h.svc.BlockSender(ctx, p, th.Id, h.acc.GetString("address")); !errors.As(err, &fe) {
		t.Errorf("the account's own address: %v", err)
	}
	if _, err := h.svc.BlockSender(ctx, h.person(h.mila), th.Id, ""); err == nil {
		t.Error("Mila blocked a sender in Jelle's thread")
	}
	// A provider that refuses the move: no rule, the thread stays.
	before, _ := h.svc.ListRules(p)
	h.box.SetFailing(errors.New("quota exceeded"))
	_, err := h.svc.BlockSender(ctx, p, th.Id, "")
	h.box.SetFailing(nil)
	if !isProviderErr(err) {
		t.Fatalf("err = %v, want a ProviderError", err)
	}
	if after, _ := h.svc.ListRules(p); len(after) != len(before) {
		t.Errorf("a refused block made a rule: %+v", after)
	}
	if !h.threadBySubject("Plans").GetBool("inbox") {
		t.Error("the thread left the Inbox")
	}
	// The rule's `to` is checked.
	for _, a := range []RuleAction{{To: "archive"}, {To: "spam", Folder: "x"}} {
		if _, err := h.svc.SaveRule(ctx, p, "", ruleInput{Match: &RuleMatch{Subject: "x"}, Action: &a}); !errors.As(err, &fe) {
			t.Errorf("action %+v was taken: %v", a, err)
		}
	}
}
