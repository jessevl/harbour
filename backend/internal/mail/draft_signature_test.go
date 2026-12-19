// @file draft_signature_test.go
// @description The signature block follows the From account: a new draft carries the account's block; changing From swaps an untouched block for the other account's, takes it away when the other account has none, and leaves a block the person edited or deleted alone; an account without a signature has no block to swap.
package mail

import (
	"context"
	"strings"
	"testing"
	"time"
)

func (h *harness) signed(address, signature string) string {
	h.t.Helper()
	a := h.addAccount("", address, testPassword)
	a.Set("signature", signature)
	if err := h.app.Save(a); err != nil {
		h.t.Fatal(err)
	}
	return a.Id
}

func TestSignatureFollowsTheFromAccount(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	p := h.person(h.jelle)
	ctx := context.Background()
	h.acc.Set("signature", "Cheers, Jelle")
	if err := h.app.Save(h.acc); err != nil {
		t.Fatal(err)
	}
	home := h.signed("home@mail.test", "The family\nvia Harbour")
	bare := h.signed("bare@mail.test", "")

	fresh := func() Draft {
		d, err := h.svc.CreateDraft(ctx, p, NewDraftInput{Account: h.acc.Id, Kind: "new"})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	move := func(d Draft, to string, body DraftBody) Draft {
		out, err := h.svc.SaveDraft(p, d.ID, DraftInput{Account: to, Body: body, Version: d.Version})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	d := fresh()
	if !strings.Contains(d.Body.HTML, "<p>--</p><p>Cheers, Jelle</p>") || !strings.Contains(d.Body.Text, "Cheers, Jelle") {
		t.Fatalf("a new draft has no block: %q", d.Body.HTML)
	}

	// Untouched: swapped, in the HTML and the text; the words above it stay.
	typed := DraftBody{HTML: strings.Replace(d.Body.HTML, "<p><br></p>", "<p>Hello Wil</p>", 1)}
	got := move(d, home, typed)
	if strings.Contains(got.Body.HTML, "Cheers, Jelle") || !strings.Contains(got.Body.HTML, "The family") || !strings.Contains(got.Body.HTML, "Hello Wil") {
		t.Errorf("swapped body = %q", got.Body.HTML)
	}
	if !strings.Contains(got.Body.Text, "via Harbour") || strings.Contains(got.Body.Text, "Cheers, Jelle") {
		t.Errorf("swapped text = %q", got.Body.Text)
	}

	// And back again, then to an account with no signature: the block goes.
	got = move(got, h.acc.Id, DraftBody{HTML: got.Body.HTML})
	if !strings.Contains(got.Body.HTML, "Cheers, Jelle") || strings.Contains(got.Body.HTML, "The family") {
		t.Errorf("swapped back = %q", got.Body.HTML)
	}
	got = move(got, bare, DraftBody{HTML: got.Body.HTML})
	if strings.Contains(got.Body.HTML, "Cheers") || strings.Contains(got.Body.HTML, "--") || !strings.Contains(got.Body.HTML, "Hello Wil") {
		t.Errorf("block not taken away: %q", got.Body.HTML)
	}

	// Edited: left alone.
	d = fresh()
	edited := strings.Replace(d.Body.HTML, "Cheers, Jelle", "Warm regards, Jelle", 1)
	if got = move(d, home, DraftBody{HTML: edited}); !strings.Contains(got.Body.HTML, "Warm regards, Jelle") || strings.Contains(got.Body.HTML, "The family") {
		t.Errorf("an edited block was swapped: %q", got.Body.HTML)
	}
	// Deleted: nothing is added.
	d = fresh()
	if got = move(d, home, DraftBody{HTML: "<p>Just this</p>"}); strings.Contains(got.Body.HTML, "The family") {
		t.Errorf("a deleted block came back: %q", got.Body.HTML)
	}
	// The account it left has no signature, so there was no block to delete: the new account's signature is added, at the end.
	d = move(fresh(), bare, DraftBody{HTML: "<p>Hi</p>"})
	if got = move(d, home, DraftBody{HTML: "<p>Hi</p>"}); !strings.HasPrefix(got.Body.HTML, "<p>Hi</p>") || !strings.Contains(got.Body.HTML, "The family") {
		t.Errorf("the signature was not added to a body that had none: %q", got.Body.HTML)
	}
	// Saving without changing the account never swaps.
	d = fresh()
	if got = move(d, "", DraftBody{HTML: d.Body.HTML}); !strings.Contains(got.Body.HTML, "Cheers, Jelle") {
		t.Errorf("the block changed without a new account: %q", got.Body.HTML)
	}
}
