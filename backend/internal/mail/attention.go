// @file attention.go
// @description WantsReader: whether automated mail still asks something of the reader (a bill or a payment request, a deadline, a code or a security warning, an appointment, something to confirm or sign, an invitation), so the built-in Updates rule leaves it in the Inbox. A pure function over the sender, the subject and the calendar method.
// Used by: refresh.go, worker.go and rules.go (the facts a rule reads), classify.go (the built-in rule).
//
// It reads the subject only: the body of automated mail is not fetched ahead. When in doubt the mail stays where
// the reader sees it, except for a newsletter: a sender that calls itself one, or a subject that sells.
package mail

import (
	"regexp"
	"strings"
)

var (
	// moneySenderRe is a sender local part that only sends bills.
	moneySenderRe = regexp.MustCompile(`^(billing|invoices?|factuur|facturen|facturatie|payments?|betalingen|incasso|debiteuren)([._+-]|$)`)
	// newsSenderRe is a sender local part that only sends news.
	newsSenderRe = regexp.MustCompile(`^(newsletters?|news|nieuwsbrief|nieuws|marketing|promo(tions?)?|offers|aanbiedingen)([._+-]|$)`)
	// answersRe is an automatic answer to a mail, which quotes that mail's subject.
	answersRe = regexp.MustCompile(`^(auto(matic|matisch)?[ -]?(reply|antwoord)|automatisch antwoord|out of (the )?office|afwezig)\b`)
	// sellsRe is a subject that sells something; the words of wantsRe in it mean nothing ("Pay less: 20% off").
	sellsRe = regexp.MustCompile(`(\d\s?%|\b(korting|discount|sale|deals?|voucher|cashback|gratis|free|newsletter|nieuwsbrief|webinar|aanbieding(en)?|black friday|last chance|laatste kans)\b)`)
	// wantsRe is a subject, folded (lower case, no accents or apostrophes), that asks something of the reader.
	wantsRe = regexp.MustCompile(`\b(` + strings.Join([]string{
		// Money.
		`invoices?`, `payments?`, `pay by`, `please pay`, `(your|new) bill`, `bill (is|for|from)`, `overdue`, `past due`, `amount due`, `direct debit`,
		`facturen`, `factuur\w*`, `betaal\w*`, `betaling\w*`, `betalen`, `tikkie`, `aanmaning\w*`, `openstaande?`, `incasso\w*`, `(uw|je|jouw|nieuwe) (rekening|nota)`, `belastingaanslag\w*`, `naheffing\w*`,
		// To do, with a deadline.
		`action (required|needed)`, `(response|reply|attention) (required|needed)`, `reminder`, `final notice`, `expir(es|ed|ing|y)`, `deadline`, `due (today|tomorrow|on|by|next|this)`,
		`actie (vereist|nodig|gevraagd)`, `herinnering\w*`, `verloopt`, `verlopen`, `vervalt`, `uiterlijk`,
		// To confirm or sign.
		`(please )?confirm (your|you)`, `please (sign|review|respond|reply|complete)`, `(sign|signature|signing) (request|required|needed)`, `ready to sign`, `bevestig (je|jouw|uw)`, `onderteken\w*`, `te ondertekenen`,
		// Codes and the safety of an account.
		`verify`, `verification`, `security (alert|warning|code)`, `(login|sign-in|access|one-time) code`, `new (sign-in|login)`, `(sign-in|login) attempt`, `password`, `passcode`,
		`verifieer`, `verificatie\w*`, `beveiligingswaarschuwing\w*`, `(inlog|toegangs)code`, `nieuwe (aanmelding|inlog\w*)`, `wachtwoord`,
		// Appointments.
		`appointments?`, `afspraak`, `afspraken`,
	}, "|") + `)\b`)
)

// WantsReader says whether automated mail asks something of the reader. imip is the method of its calendar part.
func WantsReader(fromAddr, subject, imip string) bool {
	switch imip {
	case "REQUEST", "CANCEL":
		return true
	case "REPLY": // someone's answer to an invitation: Harbour marks it on the event itself
		return false
	}
	local, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(fromAddr)), "@")
	if moneySenderRe.MatchString(local) {
		return true
	}
	s := fold(subject)
	return !newsSenderRe.MatchString(local) && !answersRe.MatchString(s) && !sellsRe.MatchString(s) && wantsRe.MatchString(s)
}
