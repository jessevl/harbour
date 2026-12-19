// @file place.go
// @description Places in a sentence (rule 7.5): a known place or alias by name, else a run of capitalised words after at, in, bij, op, to or naar; and the sender's or the recipients' home when the text says "come over", "our place", "bij ons".
//
// A free-text place is "Sports park West", "Blijdorp Zoo", "HC Parkland": it starts with a capital and runs to punctuation,
// a connector, a date or a time.
package extract

import (
	"sort"
	"strings"
)

type placeName struct {
	p    *KnownPlace
	keys []string
}

func (h *household) buildPlaceNames() {
	for i := range h.cx.Places {
		p := &h.cx.Places[i]
		for _, n := range append([]string{p.Name}, p.Aliases...) {
			var keys []string
			for _, w := range scanWords(n) {
				if w.kind == wWord {
					keys = append(keys, w.key)
				}
			}
			if len(keys) > 0 {
				h.placeNames = append(h.placeNames, placeName{p, keys})
			}
		}
	}
	sort.SliceStable(h.placeNames, func(i, j int) bool { return len(h.placeNames[i].keys) > len(h.placeNames[j].keys) })
}

// placeAt finds a known place named in ws at index from, or anywhere from there on when anywhere is set.
func (h *household) placeAt(ws []word, from int, anywhere bool) (*KnownPlace, int, int) {
	for i := from; i < len(ws); i++ {
		for _, n := range h.placeNames {
			if i+len(n.keys) <= len(ws) && matchKeys(ws[i:i+len(n.keys)], n.keys) {
				return n.p, i, i + len(n.keys)
			}
		}
		if !anywhere {
			break
		}
	}
	return nil, 0, 0
}

var determiners = set(`the de het`)

// sentencePlace is the place a sentence names after a place preposition.
func (a *analysis) sentencePlace(s *sent) *PlaceRef {
	ws := s.words
	for i, w := range ws {
		if w.kind != wWord || !placePrepositions[w.key] {
			continue
		}
		j := i + 1
		if p, _, _ := a.h.placeAt(ws, j, false); p != nil {
			return &PlaceRef{Ref: ptr(p.Ref), Text: p.Name}
		}
		if j < len(ws) && determiners[ws[j].key] {
			if p, _, _ := a.h.placeAt(ws, j+1, false); p != nil {
				return &PlaceRef{Ref: ptr(p.Ref), Text: p.Name}
			}
		}
		if r := a.capitalRun(s, j); r != nil {
			return r
		}
	}
	return nil
}

// capitalRun reads a free-text place that starts with a capital at word j.
func (a *analysis) capitalRun(s *sent, j int) *PlaceRef {
	ws := s.words
	if j >= len(ws) || ws[j].kind != wWord || !isUpper(ws[j].txt) {
		return nil
	}
	first := ws[j]
	if monthWords[first.key] || weekdayWords[first.key] || first.key == "i" || strings.HasSuffix(first.normText(), "'s") || a.isPersonName(first.key) {
		return nil
	}
	end := j + 1
	for end < len(ws) && end < j+5 && ws[end].kind == wWord && !placeStops[ws[end].key] && !strings.HasSuffix(ws[end].normText(), "'s") {
		end++
	}
	return &PlaceRef{Text: s.text[first.start:ws[end-1].end]}
}

func (a *analysis) isPersonName(k string) bool {
	for _, p := range a.cx.People {
		if key(firstName(p.Name)) == k {
			return true
		}
	}
	return false
}

// homePlace is the home an event is at when the text says so: the recipients' home in the reader's own message
// ("Nina can come"), the sender's home otherwise ("come over", "bij ons").
func (a *analysis) homePlace() *PlaceRef {
	if a.recipientHome != nil {
		return a.recipientHome
	}
	if a.homeCue && a.writer == "" {
		return a.senderHome
	}
	return nil
}
