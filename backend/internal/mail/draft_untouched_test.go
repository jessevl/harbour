// @file draft_untouched_test.go
// @description A draft nobody has edited yet (a reply or forward just opened) is not in Drafts, is reused by the next open of the same reply, ignores a save that carries what it already has, and becomes a normal draft with its first edit.
// Used by: go test.
package mail

import (
	"context"
	"strings"
	"testing"
	"time"

	"harbour/internal/sanitize"
)

func TestUntouchedReplyIsHiddenReusedAndTouchedByAnEdit(t *testing.T) {
	h := newHarness(t, Config{})
	h.start()
	h.deliver(mailSpec{from: "wil@example.org", fromName: "Wil", subject: "Play date", body: "Can Nina come?", id: "u1@example.org"})
	h.waitIndexed(1)
	msg := h.message("Play date")
	p := h.person(h.jelle)
	ctx := context.Background()

	a, err := h.svc.CreateDraft(ctx, p, NewDraftInput{Kind: "reply", ReplyTo: msg.Id})
	if err != nil || !a.Untouched {
		t.Fatalf("created %+v err %v", a, err)
	}
	b, err := h.svc.CreateDraft(ctx, p, NewDraftInput{Kind: "reply", ReplyTo: msg.Id})
	if err != nil || b.ID != a.ID {
		t.Fatalf("a second open made %q, want %q (err %v)", b.ID, a.ID, err)
	}
	if list, _ := h.svc.ListDrafts(p); len(list) != 0 {
		t.Fatalf("an untouched draft is listed: %d", len(list))
	}
	same, err := h.svc.SaveDraft(p, a.ID, DraftInput{To: a.To, Subject: a.Subject, Body: a.Body, Version: a.Version})
	if err != nil || !same.Untouched || same.Version != a.Version {
		t.Fatalf("an unchanged save touched the draft: %+v err %v", same, err)
	}
	edited, err := h.svc.SaveDraft(p, a.ID, DraftInput{To: a.To, Subject: a.Subject, Body: DraftBody{HTML: "<p>Yes!</p>"}, Version: a.Version})
	if err != nil || edited.Untouched {
		t.Fatalf("an edit left the draft untouched: %+v err %v", edited, err)
	}
	if list, _ := h.svc.ListDrafts(p); len(list) != 1 {
		t.Fatalf("an edited draft is not listed: %d", len(list))
	}
	back, err := h.svc.SaveDraft(p, a.ID, DraftInput{To: a.To, Subject: a.Subject, Body: a.Body, Version: edited.Version})
	if err != nil || !back.Untouched {
		t.Fatalf("typing and deleting again left a draft: %+v err %v", back, err)
	}
	if list, _ := h.svc.ListDrafts(p); len(list) != 0 {
		t.Fatalf("a draft back at its start is listed: %d", len(list))
	}
	again, err := h.svc.SaveDraft(p, a.ID, DraftInput{To: a.To, Subject: a.Subject, Body: DraftBody{HTML: "<p>Yes!</p>"}, Version: back.Version})
	if err != nil || again.Untouched {
		t.Fatalf("an edit after that left the draft untouched: %+v err %v", again, err)
	}
	c, err := h.svc.CreateDraft(ctx, p, NewDraftInput{Kind: "reply", ReplyTo: msg.Id})
	if err != nil || c.ID == a.ID {
		t.Fatalf("a touched draft was reused: %q err %v", c.ID, err)
	}
}

func TestReplyToAHouseholdMemberIsAddressedToThem(t *testing.T) {
	h := newHarness(t, Config{})
	h.start()
	h.deliver(mailSpec{from: "nina@harbour.test", fromName: "Nina", subject: "Dentist", body: "Can you take Tim?", id: "hm1@harbour.test"})
	h.waitIndexed(1)
	msg := h.message("Dentist")
	msg.Set("own", true) // what the index makes of a household member's mail
	if err := h.app.Save(msg); err != nil {
		t.Fatal(err)
	}
	d, err := h.svc.CreateDraft(context.Background(), h.person(h.jelle), NewDraftInput{Kind: "reply", ReplyTo: msg.Id})
	if err != nil || len(d.To) != 1 || d.To[0].Address != "nina@harbour.test" {
		t.Fatalf("to = %+v err %v", d.To, err)
	}
}

func TestADraftWithASignaturePictureIsUntouchedAgainWhenBackAtItsStart(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	p := h.person(h.jelle)
	rich, err := sanitize.ComposeSignature(`<p>Best</p><p><img src="` + pngDataURI(t) + `" alt="logo"></p>`)
	if err != nil {
		t.Fatal(err)
	}
	h.acc.Set("signatureHtml", rich.HTML)
	h.acc.Set("signature", rich.Text)
	if err := h.app.Save(h.acc); err != nil {
		t.Fatal(err)
	}
	d, err := h.svc.CreateDraft(context.Background(), p, NewDraftInput{Account: h.acc.Id, Kind: "new"})
	if err != nil || !d.Untouched || len(d.Attachments) != 1 {
		t.Fatalf("created %+v err %v", d, err)
	}
	typed, err := h.svc.SaveDraft(p, d.ID, DraftInput{Account: h.acc.Id, Body: DraftBody{HTML: "<p>x</p>" + d.Body.HTML}, Version: d.Version})
	if err != nil || typed.Untouched {
		t.Fatalf("typed %+v err %v", typed, err)
	}
	// What the editor hands back untouched: an extra blank line above and below, the picture with its width.
	shaped := "<p><br></p>" + strings.Replace(d.Body.HTML, `alt="logo">`, `alt="logo" style="width:100%">`, 1) + "<p><br></p>"
	back, err := h.svc.SaveDraft(p, d.ID, DraftInput{Account: h.acc.Id, Body: DraftBody{HTML: shaped}, Version: typed.Version})
	if err != nil || !back.Untouched {
		t.Fatalf("back at the start with only the signature's picture is still a draft: %+v err %v", back, err)
	}
	if list, _ := h.svc.ListDrafts(p); len(list) != 0 {
		t.Fatalf("a stray stub is listed: %d", len(list))
	}
}
