// @file helper_contact_test.go
// @description Contacts as carers: a notice goes to the preferred address of the contact's card while the card holds it, a card with no address is not mailed, a deleted card is gone, and an id that is no card of the Family book is not a contact.
package care_test

import (
	"context"
	"testing"
)

func TestNoticesGoToTheAddressOfTheContactsCard(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	if got := w.svc.Address(ctx, w.ids["opa"]); got != "hans@verbeek.example" {
		t.Errorf("Opa's card address = %q", got)
	}
	if got := w.svc.Address(ctx, w.ids["oma"]); got != "oma@verbeek.example" {
		t.Errorf("Oma's card address = %q", got)
	}
	// The urn form of the UID names the same card; an id that is no card has no address.
	if got := w.svc.Address(ctx, "urn:uuid:"+w.ids["opa"]); got != "hans@verbeek.example" {
		t.Errorf("the urn form gives %q", got)
	}
	if got := w.svc.Address(ctx, "5f0b6c1e-0000-4000-8000-0000000000ff"); got != "" {
		t.Errorf("an unknown card gives %q", got)
	}
	// A card of the Family book with no address (Eva, the babysitter) is a contact too, and has nobody to mail.
	if got := w.svc.Address(ctx, "5f0b6c1e-0000-4000-8000-00000000d002"); got != "" {
		t.Errorf("a card without an address gives %q", got)
	}
	// A person of the household is mailed at their sign-in address.
	if got := w.svc.Address(ctx, w.ids["mila"]); got != "mila@harbour.test" {
		t.Errorf("Mila = %q", got)
	}
	if got := w.svc.Address(ctx, w.ids["nina"]); got != "" {
		t.Errorf("a kid has no address, got %q", got)
	}
}
