// @file senderlook.go
// @description The colour and the organisation of a sender, the one place every sender avatar gets them from
// (the thread row's participants, a message's from/to/cc). A household member keeps their own hue; the caller's own
// addresses are the caller's hue. Anyone else gets a stable hue from the household's hues (never coral, and not
// gray, which stays "nobody"): an organisation one per registrable domain, so all mail from news.bol.com and
// mail.bol.com shares it, and a person (a personal mail provider, the household's own domain, or a card in the
// Family book that is a person) one per address. Only an organisation has `org`, the domain its logo is asked for.
// Used by: views.go (viewer.ref).
package mail

import (
	"hash/fnv"
	"strings"

	"harbour/internal/logos"
	"harbour/migrations"
)

// senderHues are the hues a sender can get: the household's, but gray.
var senderHues = func() []string {
	var out []string
	for _, h := range migrations.Hues {
		if h != "gray" {
			out = append(out, h)
		}
	}
	return out
}()

// hueOf is the stable hue of a key (an address or a domain).
func hueOf(key string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return senderHues[h.Sum32()%uint32(len(senderHues))]
}

// senderLook is the hue and the organisation domain ("" for a person) of a sender who is not in the household.
// home lists the registrable domains of the household's own addresses.
func senderLook(address string, card *SenderCard, home map[string]bool) (hue, org string) {
	a := strings.ToLower(strings.TrimSpace(address))
	d := logos.OrgDomain(a)
	if d == "" || logos.Freemail(d) || home[d] || (card != nil && !card.Org) {
		return hueOf(a), ""
	}
	return hueOf(d), d
}
