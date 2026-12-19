// @file people.go
// @description Who a finding is for (rule 6): the children a sentence or message names, school groups, the sender card's children, and the actors of a clause (a request to the reader, the reader or a household member writing in the first person) with their verbs and negations.
//
// A first person from outside the household is "they": never a finding, and a drive cue by them releases the reader's car.
package extract

import (
	"sort"
	"strings"
)

// household answers questions about the people of the context.
type household struct {
	cx         *Context
	order      map[string]int
	kidName    map[string]string // folded first name -> id, kids only
	byAddr     map[string]string // address -> person id
	senders    map[string]*Sender
	places     map[string]*KnownPlace
	groupKid   map[string][]string
	placeNames []placeName
	initials   [256]bool // first letters of the children's names, to skip most words without a lookup
}

func newHousehold(cx *Context) *household {
	h := &household{cx: cx, order: map[string]int{}, kidName: map[string]string{}, byAddr: map[string]string{},
		senders: map[string]*Sender{}, places: map[string]*KnownPlace{}, groupKid: map[string][]string{}}
	for i := range cx.People {
		p := &cx.People[i]
		h.order[p.ID] = i
		for _, a := range p.Addresses {
			h.byAddr[strings.ToLower(a)] = p.ID
		}
		if p.Role == "kid" {
			first := key(firstName(p.Name))
			h.kidName[first] = p.ID
			if first != "" {
				h.initials[first[0]] = true
			}
			if p.Group != nil {
				h.groupKid[*p.Group] = append(h.groupKid[*p.Group], p.ID)
			}
		}
	}
	for i := range cx.Senders {
		h.senders[strings.ToLower(cx.Senders[i].Address)] = &cx.Senders[i]
	}
	for i := range cx.Places {
		h.places[cx.Places[i].Ref] = &cx.Places[i]
	}
	h.buildPlaceNames()
	return h
}

// sorted returns ids without duplicates in household order.
func (h *household) sorted(ids []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return h.order[out[i]] < h.order[out[j]] })
	return out
}

// kidsIn names the children a run of words mentions: first names as whole words (also "Nina's") and groups.
func (h *household) kidsIn(ws []word) []string {
	var ids []string
	for i, w := range ws {
		if w.kind != wWord {
			continue
		}
		if w.key == "" || !h.initials[w.key[0]] {
			switch w.key {
			case "group", "groups", "groep", "groepen":
			default:
				continue
			}
		}
		name := strings.TrimSuffix(w.key, "s")
		if id, ok := h.kidName[w.key]; ok {
			ids = append(ids, id)
		} else if id, ok := h.kidName[name]; ok && strings.HasSuffix(w.normText(), "'s") {
			ids = append(ids, id)
		}
		switch w.key {
		case "group", "groups", "groep", "groepen":
			for j := i + 1; j < len(ws); j++ {
				n := ws[j]
				if n.kind == wWord && atoi(n.key) > 0 {
					ids = append(ids, h.groupKid[n.key]...)
					continue
				}
				if n.key == "and" || n.key == "en" || n.txt == "," || n.txt == "&" {
					continue
				}
				break
			}
		}
	}
	return h.sorted(ids)
}

// senderKids are the children a sender's card stands for: an organisation's place, a person's knowsVia and home.
func (h *household) senderKids(c *Sender) []string {
	if c == nil {
		return nil
	}
	var ids []string
	if c.Place != nil {
		if p := h.places[*c.Place]; p != nil {
			ids = append(ids, p.Children...)
		}
	}
	ids = append(ids, c.KnowsVia...)
	if c.Home != nil {
		if p := h.places[*c.Home]; p != nil {
			ids = append(ids, p.Children...)
		}
	}
	return h.sorted(ids)
}

// clause is a run of a sentence's words with one subject: a sentence is cut at semicolons, colons, commas before a
// conjunction and a conjunction before a subject pronoun.
type clause struct{ words []word }

func splitClauses(ws []word) []clause {
	var out []clause
	start := 0
	for i, w := range ws {
		cut := false
		switch {
		case w.kind == wPunct && (w.txt == ";" || w.txt == ":"):
			cut = true
		case w.kind == wPunct && w.txt == "," && i+1 < len(ws) && ws[i+1].fl&(fConjunction|fSubjectPronoun) != 0:
			cut = true
		case w.fl&fConjunction != 0 && i+1 < len(ws) && ws[i+1].fl&fSubjectPronoun != 0 && i > start:
			cut = true
			out = append(out, clause{ws[start:i]})
			start = i
			continue
		}
		if cut {
			out = append(out, clause{ws[start : i+1]})
			start = i + 1
		}
	}
	if start < len(ws) {
		out = append(out, clause{ws[start:]})
	}
	return out
}

func (c clause) has(pred func(word) bool) bool {
	for _, w := range c.words {
		if pred(w) {
			return true
		}
	}
	return false
}

func (c clause) negated() bool {
	return c.has(func(w word) bool {
		return w.kind == wWord && (w.fl&fNegation != 0 || strings.HasSuffix(w.normText(), "n't"))
	})
}

// request reports a request to the reader: "can you", "kunnen jullie", "wilt u", or an imperative with "please".
func (c clause) request() bool {
	for i, w := range c.words {
		if w.kind != wWord {
			continue
		}
		if w.key == "please" {
			return true
		}
		if i+1 < len(c.words) {
			next := c.words[i+1].key
			if modalsEN[w.key] && next == "you" {
				return true
			}
			if modalsNL[w.key] && (next == "je" || next == "jij" || next == "jullie" || next == "u") {
				return true
			}
		}
	}
	return false
}

func (c clause) firstPerson() bool {
	return c.has(func(w word) bool { return w.kind == wWord && firstPerson[w.normText()] })
}

// verbs of a clause: whether it drives, picks up, drops off, or takes (an actor verb at all).
type verbs struct {
	drive, pick, drop, other bool
}

func (v verbs) any() bool { return v.drive || v.pick || v.drop || v.other }

func (c clause) verbs() verbs {
	var v verbs
	ws := c.words
	for i, w := range ws {
		if w.kind != wWord {
			continue
		}
		switch w.key {
		case "drive", "driving", "rijden", "rijd", "rijdt", "rij":
			v.drive = true
		case "take", "bring", "collect", "brengen", "wegbrengen", "afzetten":
			v.other = true
			if w.key == "collect" {
				v.pick = true
			}
			if w.key == "wegbrengen" || w.key == "afzetten" || w.key == "brengen" {
				v.drop = true
			}
		case "ophalen":
			v.pick = true
		case "pick":
			if within(ws, i+1, 3, "up") {
				v.pick = true
			}
		case "drop":
			if within(ws, i+1, 3, "off") {
				v.drop = true
			}
		case "haal":
			if within(ws, i+1, 7, "op") {
				v.pick = true
			}
		}
	}
	if v.pick || v.drop {
		v.other = true
	}
	return v
}

// within reports whether word w stands among the n words from index i.
func within(ws []word, i, n int, w string) bool {
	for k := i; k < len(ws) && k < i+n; k++ {
		if ws[k].kind == wWord && ws[k].key == w {
			return true
		}
	}
	return false
}

// bringsKid reports "bring <kid or pronoun>" (a drop-off) in an English clause.
func (h *household) bringsKid(c clause) bool {
	for i, w := range c.words {
		if w.key == "bring" && i+1 < len(c.words) {
			n := c.words[i+1]
			if _, ok := h.kidName[n.key]; ok || pronounObjects[n.key] || n.key == "your" && i+2 < len(c.words) && c.words[i+2].key == "child" {
				return true
			}
		}
	}
	return false
}

// firstName is the first word of a name, "" for an empty one.
func firstName(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return ""
}
