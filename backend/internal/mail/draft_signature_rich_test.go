// @file draft_signature_rich_test.go
// @description A rich signature: it is saved as sanitized HTML with its plain text beside it (script, remote pictures and a picture that is too big or not one are refused or dropped), a new draft carries it with its picture as an inline picture of the draft, a plain signature from before reads as paragraphs, and changing From swaps the block with the picture whatever id the picture got.
// Used by: go test.
package mail

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"harbour/internal/sanitize"
)

func pngDataURI(t *testing.T) string {
	t.Helper()
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(tinyPNG(t))
}

func TestRichSignatureWithAPictureFollowsTheFromAccount(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	p := h.person(h.jelle)
	ctx := context.Background()

	rich, err := sanitize.ComposeSignature(`<p><strong>Jelle</strong> · <a href="https://example.org/">example.org</a></p><p><span style="color:#1a73e8">Harbour</span></p><p><img src="` + pngDataURI(t) + `" alt="logo"></p><script>x()</script><img src="https://t.example/p.gif">`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rich.HTML, "script") || strings.Contains(rich.HTML, "t.example") || !strings.Contains(rich.HTML, "<strong>Jelle</strong>") || !strings.Contains(rich.HTML, `src="data:image/png;base64,`) || !strings.Contains(rich.Text, "[picture: logo]") {
		t.Fatalf("rich signature = %+v", rich)
	}
	h.acc.Set("signatureHtml", rich.HTML)
	h.acc.Set("signature", rich.Text)
	if err := h.app.Save(h.acc); err != nil {
		t.Fatal(err)
	}
	other := h.signed("other@mail.test", "Plain words")

	d, err := h.svc.CreateDraft(ctx, p, NewDraftInput{Account: h.acc.Id, Kind: "new"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.Body.HTML, "<p>--</p><p><strong>Jelle</strong>") || !strings.Contains(d.Body.HTML, `<img src="cid:att`) || strings.Contains(d.Body.HTML, "data:") {
		t.Fatalf("draft body = %q", d.Body.HTML)
	}
	if len(d.Attachments) != 1 || !d.Attachments[0].Inline || d.Attachments[0].Type != "image/png" {
		t.Fatalf("attachments = %+v", d.Attachments)
	}

	// Moving to another account swaps the block (the picture's id differs per draft) and the picture is not sent any more.
	got, err := h.svc.SaveDraft(p, d.ID, DraftInput{Account: other, Body: DraftBody{HTML: d.Body.HTML}, Version: d.Version})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.Body.HTML, "Jelle") || !strings.Contains(got.Body.HTML, "Plain words") || strings.Contains(got.Body.HTML, "<img") {
		t.Errorf("swapped body = %q", got.Body.HTML)
	}
}

func TestSignatureRefusesABigPictureAndAPlainOneReadsAsParagraphs(t *testing.T) {
	big := base64.StdEncoding.EncodeToString(append(tinyPNG(t), make([]byte, sanitize.MaxSignaturePicture)...))
	if _, err := sanitize.ComposeSignature(`<p><img src="data:image/png;base64,` + big + `"></p>`); err == nil {
		t.Error("a picture over 200 KB was accepted")
	}
	if _, err := sanitize.ComposeSignature(`<p><img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString([]byte("not a picture at all")) + `"></p>`); err == nil {
		t.Error("something that is not a picture was accepted")
	}
	h := newHarness(t, Config{Poll: time.Hour})
	h.acc.Set("signature", "Cheers\nJelle")
	if err := h.app.Save(h.acc); err != nil {
		t.Fatal(err)
	}
	if got := signatureHTML(h.acc); got != "<p>Cheers</p><p>Jelle</p>" {
		t.Errorf("a plain signature reads as %q", got)
	}
}

func TestAliasKeepsARichSignatureOfItsOwn(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	p := h.person(h.jelle)
	ctx := context.Background()
	list := []Alias{{Address: "shop@example.org", Name: "The shop", SignatureHTML: `<p><strong>Shop team</strong></p><script>x()</script><p><img src="` + pngDataURI(t) + `" alt="logo"></p>`}}
	view, err := h.svc.PatchAccount(ctx, p, h.acc.Id, AccountPatch{Aliases: &list})
	if err != nil {
		t.Fatal(err)
	}
	got := view.Aliases[0]
	if strings.Contains(got.SignatureHTML, "script") || !strings.Contains(got.SignatureHTML, "<strong>Shop team</strong>") || got.Signature != "Shop team\n[picture: logo]" && !strings.Contains(got.Signature, "Shop team") {
		t.Fatalf("alias = %+v", got)
	}
	d, err := h.svc.CreateDraft(ctx, p, NewDraftInput{Account: h.acc.Id, Kind: "new"})
	if err != nil {
		t.Fatal(err)
	}
	moved, err := h.svc.SaveDraft(p, d.ID, DraftInput{Account: h.acc.Id, From: "shop@example.org", Body: DraftBody{HTML: d.Body.HTML}, Version: d.Version})
	if err != nil || !strings.Contains(moved.Body.HTML, "<strong>Shop team</strong>") || !strings.Contains(moved.Body.HTML, "cid:") {
		t.Fatalf("body after From moved to the alias = %q err %v", moved.Body.HTML, err)
	}
}

func TestSignatureIsAddedAboveTheQuoteWhenFromMovesToASignedAddress(t *testing.T) {
	h := newHarness(t, Config{})
	h.start()
	h.deliver(mailSpec{from: "wil@example.org", fromName: "Wil", subject: "Hi", body: "Hello", id: "sg1@example.org"})
	h.waitIndexed(1)
	msg := h.message("Hi")
	p := h.person(h.jelle)
	ctx := context.Background()
	list := []Alias{{Address: "shop@example.org", Signature: "Shop team"}}
	if _, err := h.svc.PatchAccount(ctx, p, h.acc.Id, AccountPatch{Aliases: &list}); err != nil {
		t.Fatal(err)
	}
	d, err := h.svc.CreateDraft(ctx, p, NewDraftInput{Kind: "reply", ReplyTo: msg.Id})
	if err != nil {
		t.Fatal(err)
	}
	moved, err := h.svc.SaveDraft(p, d.ID, DraftInput{Account: h.acc.Id, From: "shop@example.org", To: d.To, Subject: d.Subject, Body: DraftBody{HTML: d.Body.HTML}, Version: d.Version})
	if err != nil {
		t.Fatal(err)
	}
	sig, quote := strings.Index(moved.Body.HTML, "Shop team"), strings.Index(moved.Body.HTML, "<blockquote>")
	if sig < 0 || quote < 0 || sig > quote {
		t.Fatalf("the signature should sit above the quote: %q", moved.Body.HTML)
	}
}

func TestForwardPutsTheSignatureAboveTheForwardedBlockWithOneBlankLine(t *testing.T) {
	h := newHarness(t, Config{})
	h.start()
	h.deliver(mailSpec{from: "wil@example.org", fromName: "Wil", subject: "Plans", body: "First line\n\nSecond line", id: "fw1@example.org"})
	h.waitIndexed(1)
	msg := h.message("Plans")
	p := h.person(h.jelle)
	ctx := context.Background()
	list := []Alias{{Address: "shop@example.org", Signature: "Shop team"}}
	if _, err := h.svc.PatchAccount(ctx, p, h.acc.Id, AccountPatch{Aliases: &list}); err != nil {
		t.Fatal(err)
	}
	// With no signature the header follows the cursor's line; the original's blank lines are tightened.
	d, err := h.svc.CreateDraft(ctx, p, NewDraftInput{Kind: "forward", Forward: msg.Id})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(d.Body.HTML, "<p><br></p><p>---------- Forwarded message") || strings.Contains(d.Body.HTML, "</p><p><br></p><p>Second") {
		t.Fatalf("forward without a signature: %q", d.Body.HTML)
	}
	// Writing from a signed address puts the signature above the block, one blank line between them.
	moved, err := h.svc.SaveDraft(p, d.ID, DraftInput{Account: h.acc.Id, From: "shop@example.org", To: d.To, Subject: d.Subject, Body: DraftBody{HTML: d.Body.HTML}, Version: d.Version})
	if err != nil {
		t.Fatal(err)
	}
	sig, block := strings.Index(moved.Body.HTML, "Shop team"), strings.Index(moved.Body.HTML, "<p>---------- Forwarded message")
	if sig < 0 || block < 0 || sig > block {
		t.Fatalf("the signature should sit above the forwarded block: %q", moved.Body.HTML)
	}
	if !strings.Contains(moved.Body.HTML, "Shop team</p><p><br></p><p>---------- Forwarded message") || strings.Contains(moved.Body.HTML, "<p><br></p><p><br></p><p>---------- Forwarded") {
		t.Fatalf("one blank line between the signature and the block: %q", moved.Body.HTML)
	}
}

// The cursor's line is the only blank paragraph above the `--`, and the signature follows it at once, in a new mail, a
// reply and a forward.
func TestSignatureSitsDirectlyUnderTheCursorLine(t *testing.T) {
	h := newHarness(t, Config{})
	h.start()
	h.acc.Set("signature", "Cheers, Jelle")
	if err := h.app.Save(h.acc); err != nil {
		t.Fatal(err)
	}
	h.deliver(mailSpec{from: "wil@example.org", fromName: "Wil", subject: "Plans", body: "First line", id: "sd1@example.org"})
	h.waitIndexed(1)
	msg := h.message("Plans")
	p := h.person(h.jelle)
	ctx := context.Background()
	const sig = "<p><br></p><p>--</p><p>Cheers, Jelle</p>"
	for _, in := range []NewDraftInput{{Account: h.acc.Id, Kind: "new"}, {Kind: "reply", ReplyTo: msg.Id}, {Kind: "forward", Forward: msg.Id}} {
		d, err := h.svc.CreateDraft(ctx, p, in)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(d.Body.HTML, sig) || strings.Contains(d.Body.HTML, "<p><br></p><p><br></p><p>--</p>") {
			t.Errorf("%s: one blank line, then the separator and the signature: %q", in.Kind, d.Body.HTML)
		}
	}
}
