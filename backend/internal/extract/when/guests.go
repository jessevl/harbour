// guests.go: guests in a typed line, found before the other matchers run: an e-mail address ("with anna@example.test",
// "met anna@example.test en bob@example.test") and "with <name>" / "met <name>" where the name is one of the household's
// contacts (full name, or a first name that only one contact has; the household's own people are left to the people
// matcher). The words, with their connector, are blanked to spaces in the line the matchers see, so offsets stay the same
// and neither the title nor the place takes them. Twin of frontend/src/lib/when/guests.ts.

package when

import (
	"regexp"
	"sort"
	"strings"
)

// Contact is a person of the contacts a line can name after "with".
type Contact struct{ Name, Email string }

// Guest is a person invited by the line; Name is empty for an address typed in full.
type Guest struct{ Email, Name string }

var emailPattern = regexp.MustCompile(`(?i)(\b(?:with|met|and|en)\s+)?([A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+)`)

// blank replaces the bytes [start, end) with spaces; the length stays, so every offset still holds.
func blank(text string, start, end int) string {
	return text[:start] + strings.Repeat(" ", end-start) + text[end:]
}

type foundGuests struct {
	masked string
	guests []Guest
	spans  []byteSpan
}

type byteSpan struct{ start, end int }

func findGuests(text string, c Context) foundGuests {
	f := foundGuests{masked: text}
	add := func(g Guest) {
		for _, have := range f.guests {
			if strings.EqualFold(have.Email, g.Email) {
				return
			}
		}
		f.guests = append(f.guests, g)
	}
	for _, m := range emailPattern.FindAllStringSubmatchIndex(text, -1) {
		add(Guest{Email: text[m[4]:m[5]]})
		f.spans = append(f.spans, byteSpan{start: m[4], end: m[5]})
		f.masked = blank(f.masked, m[0], m[1])
	}
	type entry struct {
		contact Contact
		norms   []string
	}
	households := map[string]bool{}
	for _, p := range c.People {
		if t := tokenize(p.Name); len(t) > 0 {
			households[t[0].norm] = true
		}
	}
	var entries []entry
	firsts := map[string]int{}
	for _, ct := range c.Contacts {
		if ct.Email == "" {
			continue
		}
		var norms []string
		for _, t := range tokenize(ct.Name) {
			norms = append(norms, t.norm)
		}
		if len(norms) == 0 || households[norms[0]] {
			continue
		}
		entries = append(entries, entry{ct, norms})
		firsts[norms[0]]++
	}
	if len(entries) > 0 {
		tokens := tokenize(f.masked)
		for i, tk := range tokens {
			if tk.norm != "with" && tk.norm != "met" {
				continue
			}
			bestLen := 0
			var best Contact
			for _, e := range entries {
				var options [][]string
				if len(e.norms) > 1 {
					options = append(options, e.norms)
				}
				if firsts[e.norms[0]] == 1 {
					options = append(options, e.norms[:1])
				}
				for _, option := range options {
					ok := true
					for k, n := range option {
						if i+1+k >= len(tokens) || tokens[i+1+k].norm != n {
							ok = false
							break
						}
					}
					if ok && len(option) > bestLen {
						bestLen, best = len(option), e.contact
					}
				}
			}
			if bestLen == 0 {
				continue
			}
			start, end := tokens[i+1].start, tokens[i+bestLen].end
			add(Guest{Email: best.Email, Name: best.Name})
			f.spans = append(f.spans, byteSpan{start: start, end: end})
			f.masked = blank(f.masked, tk.start, end)
		}
	}
	sort.Slice(f.spans, func(a, b int) bool { return f.spans[a].start < f.spans[b].start })
	return f
}
