// @file draft_recipients_test.go
// @description Who a reply and a reply to all are addressed to: Reply answers the sender only, Reply all adds everyone else but the account's own addresses, and a message the person sent is answered to its own recipients (as mail clients do).
package mail

import (
	"context"
	"testing"
)

func addrs(rs []Recipient) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.Address)
	}
	return out
}

func sameAddrs(t *testing.T, what string, got []Recipient, want ...string) {
	t.Helper()
	g := addrs(got)
	if len(g) != len(want) {
		t.Fatalf("%s = %v, want %v", what, g, want)
	}
	for i := range want {
		if g[i] != want[i] {
			t.Fatalf("%s = %v, want %v", what, g, want)
		}
	}
}

func TestReplyAddressesTheSenderOnlyAndReplyAllEveryone(t *testing.T) {
	h := newHarness(t, Config{})
	h.start()
	ctx := context.Background()
	h.deliver(mailSpec{from: "koos@example.org", fromName: "Koos", to: "jelle@mail.test>, <mila@example.org", subject: "Car pool", id: "cp1@example.org", headers: map[string]string{"Cc": "faas@example.org"}})
	h.waitIndexed(1)
	msg := h.message("Car pool")
	reply, err := h.svc.CreateDraft(ctx, h.person(h.jelle), NewDraftInput{Kind: "reply", ReplyTo: msg.Id})
	if err != nil {
		t.Fatal(err)
	}
	sameAddrs(t, "reply To", reply.To, "koos@example.org")
	sameAddrs(t, "reply Cc", reply.Cc)
	all, err := h.svc.CreateDraft(ctx, h.person(h.jelle), NewDraftInput{Kind: "reply-all", ReplyTo: msg.Id})
	if err != nil {
		t.Fatal(err)
	}
	sameAddrs(t, "reply-all To", all.To, "koos@example.org", "mila@example.org")
	sameAddrs(t, "reply-all Cc", all.Cc, "faas@example.org")
}

func TestReplyToAMailISentGoesToItsRecipients(t *testing.T) {
	h := newHarness(t, Config{})
	h.start()
	ctx := context.Background()
	h.deliver(mailSpec{from: "jelle@mail.test", fromName: "Jelle", to: "koos@example.org", subject: "Rota", id: "rota1@mail.test", headers: map[string]string{"Cc": "mila@example.org"}})
	h.waitIndexed(1)
	msg := h.message("Rota")
	reply, err := h.svc.CreateDraft(ctx, h.person(h.jelle), NewDraftInput{Kind: "reply", ReplyTo: msg.Id})
	if err != nil {
		t.Fatal(err)
	}
	sameAddrs(t, "reply To", reply.To, "koos@example.org")
	sameAddrs(t, "reply Cc", reply.Cc)
}

func TestForwardingAnotherMessageOfTheThreadCarriesThatMessagesAttachments(t *testing.T) {
	h := newHarness(t, Config{})
	h.start()
	ctx := context.Background()
	h.deliver(mailSpec{from: "koos@example.org", fromName: "Koos", subject: "Car pool", id: "cp1@example.org", attach: true})
	h.deliver(mailSpec{from: "koos@example.org", fromName: "Koos", subject: "Re: Car pool", id: "cp2@example.org", inReplyTo: "cp1@example.org", refs: "cp1@example.org"})
	h.waitIndexed(2)
	var withFile, without string
	for _, subject := range []string{"Car pool", "Re: Car pool"} {
		m := h.message(subject)
		if subject == "Car pool" {
			withFile = m.Id
		} else {
			without = m.Id
		}
	}
	// The newest message is forwarded first and left untouched; forwarding the older one then must not hand that draft back.
	first, err := h.svc.CreateDraft(ctx, h.person(h.jelle), NewDraftInput{Kind: "forward", Forward: without})
	if err != nil || len(first.Attachments) != 0 {
		t.Fatalf("forward without a file: %+v %v", first.Attachments, err)
	}
	second, err := h.svc.CreateDraft(ctx, h.person(h.jelle), NewDraftInput{Kind: "forward", Forward: withFile})
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Attachments) != 1 || second.Attachments[0].Name != "a.pdf" {
		t.Fatalf("forward kept the attachments: %+v", second.Attachments)
	}
}
