// @file lang.go
// @description The small public helpers around a message: its language (rule 3), whether it asks the reader something (tray rule 5), and whether it is automated mail (tray rule 4).
// Used by: internal/mail (classification, quick replies).
package extract

import (
	"strings"
)

// language is "nl" when the text has three or more of the Dutch marker words, else "en". It chooses templates only.
func language(text string) string {
	n := 0
	for _, w := range scanWords(text) {
		if w.kind == wWord && dutchMarkers[w.key] {
			if n++; n >= 3 {
				return "nl"
			}
		}
	}
	return "en"
}

// Language is the language of a message, "en" or "nl".
func Language(m Message) string {
	return language(cleanText(m.Text) + " " + m.Subject)
}

// AsksReader reports a sentence addressed to the reader that ends in a question mark and contains "you", "your", "je",
// "jij", "jou", "jouw", "jullie" or "u" (tray rule 5's question part). The reader is not needed to decide it.
func AsksReader(m Message) bool {
	for _, s := range splitSentences(cleanText(m.Text)) {
		if !strings.HasSuffix(strings.TrimRight(s.text, "\"') "), "?") {
			continue
		}
		for _, w := range scanWords(s.text) {
			if w.kind == wWord && youWords[w.key] {
				return true
			}
		}
	}
	return false
}

// Automated reports mail that is not read for findings and goes to Updates (tray rule 4): list headers, bulk or
// auto-submitted mail, an iMIP reply, or a sender local part of a machine.
func Automated(m Message) bool {
	h := map[string]string{}
	for k, v := range m.Headers {
		h[strings.ToLower(k)] = strings.TrimSpace(v)
	}
	if h["list-id"] != "" || h["list-unsubscribe"] != "" {
		return true
	}
	switch strings.ToLower(h["precedence"]) {
	case "bulk", "list", "junk":
		return true
	}
	if v := strings.ToLower(h["auto-submitted"]); v != "" && v != "no" {
		return true
	}
	if m.Calendar != nil && icalMethod(*m.Calendar) == "REPLY" {
		return true
	}
	local, _, _ := strings.Cut(strings.ToLower(m.From.Address), "@")
	return automatedLocalParts[local]
}
