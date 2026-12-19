// @file domain.go
// @description Which part of a sender's address names an organisation: the registrable domain of the address
// (news.bol.com and mail.bol.com are both bol.com, by the public suffix list), the short list of personal mail
// providers whose senders are people and never an organisation, and the strict check of a domain a logo is asked for.
// Used by: internal/mail (a sender's colour and organisation, the logo route), lookup.go.
package logos

import (
	"net/netip"
	"regexp"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// freemailExact are personal mail providers named by their whole domain.
var freemailExact = map[string]bool{
	"gmail.com": true, "googlemail.com": true, "icloud.com": true, "me.com": true, "mac.com": true,
	"msn.com": true, "aol.com": true, "proton.me": true, "protonmail.com": true, "pm.me": true,
	"tutanota.com": true, "tuta.io": true, "fastmail.com": true, "zoho.com": true, "mail.com": true,
	"kpnmail.nl": true, "kpnplanet.nl": true, "ziggo.nl": true, "hetnet.nl": true, "planet.nl": true, "home.nl": true,
	"chello.nl": true, "xs4all.nl": true, "upcmail.nl": true, "casema.nl": true, "quicknet.nl": true,
	"telenet.be": true, "skynet.be": true, "proximus.be": true, "web.de": true, "t-online.de": true, "freenet.de": true,
	"orange.fr": true, "free.fr": true, "laposte.net": true, "libero.it": true, "seznam.cz": true, "yandex.com": true,
	"comcast.net": true, "btinternet.com": true,
}

// freemailBrands are providers with a domain in many countries (hotmail.nl, yahoo.co.uk, gmx.de): the first label of
// the registrable domain.
var freemailBrands = map[string]bool{"hotmail": true, "outlook": true, "live": true, "yahoo": true, "ymail": true, "gmx": true}

// OrgDomain is the registrable domain of an address ("news@mail.bol.com" → "bol.com") or of a host, lower case; ""
// when there is none (no "@", an address literal, a bare suffix).
func OrgDomain(addressOrHost string) string {
	s := strings.ToLower(strings.TrimSpace(addressOrHost))
	if i := strings.LastIndexByte(s, '@'); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimSuffix(s, ".")
	if !validHost(s) {
		return ""
	}
	d, err := publicsuffix.EffectiveTLDPlusOne(s)
	if err != nil {
		return ""
	}
	return d
}

// Freemail reports whether a registrable domain belongs to a personal mail provider: its senders are people, coloured
// per address, and nothing is fetched for them.
func Freemail(domain string) bool {
	d := strings.ToLower(domain)
	if freemailExact[d] {
		return true
	}
	first, _, _ := strings.Cut(d, ".")
	return freemailBrands[first]
}

// ValidDomain reports whether d may be asked for a logo: a lower-case registrable domain of letters, digits and
// hyphens, not an address, and not a personal mail provider.
func ValidDomain(d string) bool {
	return d != "" && d == strings.ToLower(d) && validHost(d) && OrgDomain(d) == d && !Freemail(d)
}

// Reserved reports whether a domain ends in a name that never reaches the public internet (RFC 2606, RFC 6761 and
// the usual home-network names): the real lookup never asks about one.
func Reserved(d string) bool {
	tld := d[strings.LastIndexByte(d, '.')+1:]
	switch tld {
	case "example", "test", "invalid", "localhost", "local", "internal", "lan", "home", "localdomain", "arpa", "onion", "corp":
		return true
	}
	return false
}

var labelRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// validHost accepts a dotted host name of at least two labels that is not an IP address.
func validHost(s string) bool {
	if len(s) == 0 || len(s) > 253 || !strings.Contains(s, ".") {
		return false
	}
	if _, err := netip.ParseAddr(s); err == nil {
		return false
	}
	labels := strings.Split(s, ".")
	for _, l := range labels {
		if !labelRe.MatchString(l) {
			return false
		}
	}
	// A top-level label is never all digits (that is an address written oddly).
	return strings.Trim(labels[len(labels)-1], "0123456789") != ""
}
