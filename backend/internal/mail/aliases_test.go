// @file aliases_test.go
// @description Sending from an alias: an account keeps typed aliases (checked, no duplicates, not its own address), the From list names every address, a reply to a mail sent to an alias is written from it with the alias's own signature and without it among the recipients, a draft moved between addresses swaps the signature, and the sent message has the alias in From while an IMAP account's envelope stays the login.
package mail

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestAliasesChecked(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	p := h.person(h.jelle)
	patch := func(list []Alias) error {
		_, err := h.svc.PatchAccount(context.Background(), p, h.acc.Id, AccountPatch{Aliases: &list})
		return err
	}
	for name, list := range map[string][]Alias{
		"not an address": {{Address: "nope"}},
		"duplicate":      {{Address: "a@x.test"}, {Address: "A@x.test"}},
		"the main one":   {{Address: strings.ToUpper(h.acc.GetString("address"))}},
	} {
		if patch(list) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := patch([]Alias{{Address: " Shop@Example.org ", Name: "The shop", Signature: "Shop team"}}); err != nil {
		t.Fatal(err)
	}
	v, err := h.svc.Accounts(p)
	if err != nil || len(v) == 0 || len(v[0].Aliases) != 1 || v[0].Aliases[0].Address != "shop@example.org" {
		t.Fatalf("accounts = %+v %v", v, err)
	}
}

func TestReplyFromTheAliasItWasSentTo(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	p := h.person(h.jelle)
	ctx := context.Background()
	h.acc.Set("signature", "Cheers, Jelle")
	if err := h.app.Save(h.acc); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.PatchAccount(ctx, p, h.acc.Id, AccountPatch{Aliases: &[]Alias{{Address: "shop@example.org", Name: "The shop", Signature: "Shop team"}}}); err != nil {
		t.Fatal(err)
	}
	h.start()
	h.deliver(mailSpec{from: "wil@example.org", to: "shop@example.org", subject: "ALIAS-ask", body: "Do you have it?", id: "alias-1@example.org"})
	h.deliver(mailSpec{from: "wil@example.org", to: "jelle@mail.test", subject: "MAIN-ask", body: "Hi", id: "alias-2@example.org"})
	h.waitIndexed(2)

	from, err := h.svc.From(ctx, p)
	if err != nil || len(from) != 2 || from[0].Alias || !from[1].Alias || from[1].Address != "shop@example.org" || from[1].Name != "The shop" {
		t.Fatalf("from = %+v %v", from, err)
	}

	d, err := h.svc.CreateDraft(ctx, p, NewDraftInput{Kind: "reply", ReplyTo: h.message("ALIAS-ask").Id})
	if err != nil {
		t.Fatal(err)
	}
	if d.From != "shop@example.org" || !strings.Contains(d.Body.Text, "Shop team") || strings.Contains(d.Body.Text, "Cheers, Jelle") {
		t.Fatalf("reply to the alias: from %q body %q", d.From, d.Body.Text)
	}
	if len(d.To) != 1 || d.To[0].Address != "wil@example.org" {
		t.Errorf("to = %v", d.To)
	}
	plain, err := h.svc.CreateDraft(ctx, p, NewDraftInput{Kind: "reply-all", ReplyTo: h.message("MAIN-ask").Id})
	if err != nil || plain.From != "" || !strings.Contains(plain.Body.Text, "Cheers, Jelle") {
		t.Fatalf("reply to the main address: from %q body %q err %v", plain.From, plain.Body.Text, err)
	}

	// The message is from the alias; the envelope is the login.
	d, err = h.svc.SaveDraft(p, d.ID, DraftInput{Account: h.acc.Id, From: d.From, To: d.To, Subject: d.Subject, Body: d.Body, Version: d.Version})
	if err != nil {
		t.Fatal(err)
	}
	acc, _ := h.app.FindRecordById("mail_accounts", h.acc.Id)
	built, err := h.svc.buildMessage(d, acc, true)
	if err != nil {
		t.Fatal(err)
	}
	if raw := string(built.Raw); !strings.Contains(raw, "shop@example.org") || !strings.Contains(raw, "The shop") || built.From != "jelle@mail.test" {
		t.Errorf("envelope %q, message:\n%s", built.From, raw)
	}

	// Back to the main address: the signature follows.
	back, err := h.svc.SaveDraft(p, d.ID, DraftInput{Account: h.acc.Id, From: "", To: d.To, Subject: d.Subject, Body: d.Body, Version: d.Version})
	if err != nil || back.From != "" || !strings.Contains(back.Body.Text, "Cheers, Jelle") || strings.Contains(back.Body.Text, "Shop team") {
		t.Fatalf("back: from %q body %q err %v", back.From, back.Body.Text, err)
	}
	// An address the account does not have falls back to the main one.
	odd, err := h.svc.SaveDraft(p, d.ID, DraftInput{Account: h.acc.Id, From: "ceo@elsewhere.test", To: d.To, Subject: d.Subject, Body: back.Body, Version: back.Version})
	if err != nil || odd.From != "" {
		t.Errorf("unknown address kept: %q %v", odd.From, err)
	}
}

func TestAliasCountsAsMe(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	p := h.person(h.jelle)
	if _, err := h.svc.PatchAccount(context.Background(), p, h.acc.Id, AccountPatch{Aliases: &[]Alias{{Address: "shop@example.org"}}}); err != nil {
		t.Fatal(err)
	}
	acc, _ := h.app.FindRecordById("mail_accounts", h.acc.Id)
	if !h.svc.accountAddresses(h.app, acc)["shop@example.org"] {
		t.Error("a mail from an alias is not counted as the account's own")
	}
	v, err := h.svc.newViewer(p)
	if err != nil || !v.mine["shop@example.org"] {
		t.Errorf("the reader does not call an alias \"you\": %v %v", v, err)
	}
}
