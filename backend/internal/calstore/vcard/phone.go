// @file phone.go
// @description Phone number normalisation to E.164 for duplicate keys (contacts.md, Duplicates).
// Used by: ReadIndex, internal/contacts (paste-to-parse).
package vcard

import "strings"

// callingCodes maps a region to its country calling code, and says whether national numbers carry a trunk 0.
var callingCodes = map[string]struct {
	code  string
	trunk bool
}{
	"NL": {"31", true}, "BE": {"32", true}, "DE": {"49", true}, "FR": {"33", true}, "GB": {"44", true}, "IE": {"353", true},
	"ES": {"34", false}, "IT": {"39", false}, "PT": {"351", false}, "AT": {"43", true}, "CH": {"41", true}, "LU": {"352", false},
	"DK": {"45", false}, "SE": {"46", true}, "NO": {"47", false}, "FI": {"358", true}, "PL": {"48", false}, "US": {"1", false}, "CA": {"1", false},
	"AU": {"61", true}, "NZ": {"64", true}, "TR": {"90", true}, "MA": {"212", true}, "SR": {"597", false}, "ZA": {"27", true},
}

// NormalizePhone turns a number into E.164 for the region: spaces, dashes, dots and brackets go, 00 becomes +, and a
// leading trunk 0 becomes the country code. Numbers with fewer than 8 digits are not keys (false). An extension
// ("x12", ";ext=12") is dropped. For a region Harbour does not know a national number is returned as its digits.
func NormalizePhone(s, region string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) > 4 && strings.EqualFold(s[:4], "tel:") {
		s = s[4:]
	}
	if i := strings.IndexAny(s, ";"); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexAny(strings.ToLower(s), "x"); i >= 0 {
		s = s[:i]
	}
	s = strings.ReplaceAll(s, "(0)", "")
	plus := strings.HasPrefix(s, "+")
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	digits := b.String()
	switch {
	case plus:
	case strings.HasPrefix(digits, "00"):
		digits, plus = digits[2:], true
	default:
		cc, ok := callingCodes[strings.ToUpper(region)]
		switch {
		case !ok:
		case cc.trunk && strings.HasPrefix(digits, "0"):
			digits, plus = cc.code+digits[1:], true
		case !cc.trunk && !strings.HasPrefix(digits, cc.code) && len(digits) >= 8:
			digits, plus = cc.code+digits, true
		}
	}
	if len(digits) < 8 {
		return "", false
	}
	if plus {
		return "+" + digits, true
	}
	return digits, true
}
