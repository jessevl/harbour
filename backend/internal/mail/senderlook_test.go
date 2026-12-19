// @file senderlook_test.go
// @description Tests the colour and organisation of a sender: stable, never gray, one colour per organisation domain,
// one per address for people (personal providers, the household's own domain, a person's card).
package mail

import (
	"fmt"
	"slices"
	"testing"
)

func TestSenderLook(t *testing.T) {
	home := map[string]bool{"harbour.test": true}
	h1, o1 := senderLook("news@mail.bol.com", nil, home)
	h2, o2 := senderLook("Orders@BOL.com", nil, home)
	if o1 != "bol.com" || o2 != "bol.com" || h1 != h2 {
		t.Errorf("one organisation: %s/%s %s/%s", h1, o1, h2, o2)
	}
	if h, _ := senderLook("news@mail.bol.com", nil, home); h != h1 {
		t.Error("the same sender always gets the same colour")
	}
	for _, a := range []string{"silke@gmail.com", "piet@hotmail.nl", "nina@harbour.test"} {
		if _, org := senderLook(a, nil, home); org != "" {
			t.Errorf("%s is a person: org %q", a, org)
		}
	}
	if _, org := senderLook("koos@bakker.example", &SenderCard{UID: "c"}, home); org != "" {
		t.Error("a sender whose card is a person gets no logo")
	}
	if _, org := senderLook("info@rozenhoek.example", &SenderCard{UID: "s", Org: true}, home); org != "rozenhoek.example" {
		t.Error("a sender whose card is an organisation keeps its domain")
	}
	// Two people at one provider are told apart; across many senders every sender hue is used and gray never is.
	a, _ := senderLook("a@gmail.com", nil, home)
	seen := map[string]bool{}
	differs := false
	for _, s := range []string{"b@gmail.com", "c@gmail.com", "d@gmail.com", "e@gmail.com", "f@gmail.com", "g@gmail.com", "h@gmail.com"} {
		h, _ := senderLook(s, nil, home)
		differs = differs || h != a
	}
	if !differs {
		t.Error("people at one provider get colours of their own")
	}
	for i := range 400 {
		h, _ := senderLook(fmt.Sprintf("news@shop%d.nl", i), nil, home)
		seen[h] = true
	}
	if seen["gray"] || len(seen) != len(senderHues) || slices.Contains(senderHues, "coral") {
		t.Errorf("hues used: %v", seen)
	}
}
