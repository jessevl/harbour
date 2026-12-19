// match_places.go: places after a connector. Known places (names and aliases from the household, the longest wins) are
// found after at/bij/@ and also after in/op; free text is allowed only after at/bij/@ and runs to the next recognised
// span, so select.go adds it once the other spans are chosen. The connector stays outside the span and leaves the title
// with it. Mirrors frontend/src/lib/when/match/places.ts.

package when

type placeEntry struct {
	norms []string
	ref   string
}

func placeEntries(e *env) []placeEntry {
	var out []placeEntry
	for _, p := range e.ctx.Places {
		names := append([]string{p.Name}, p.Aliases...)
		for _, name := range names {
			var norms []string
			for _, t := range tokenize(name) {
				norms = append(norms, t.norm)
			}
			if len(norms) > 0 {
				out = append(out, placeEntry{norms, p.Ref})
			}
		}
	}
	return out
}

func matchPlaces(e *env) []candidate {
	var out []candidate
	all := placeEntries(e)
	for i := range e.tokens {
		w := e.norm(i)
		if !placeFreeConnectors[w] && !placeKnownConnectors[w] {
			continue
		}
		var best *placeEntry
		for k := range all {
			cand := &all[k]
			match := true
			for j, n := range cand.norms {
				match = match && e.norm(i+1+j) == n
			}
			if match && (best == nil || len(cand.norms) > len(best.norms)) {
				best = cand
			}
		}
		if best != nil {
			ref := best.ref
			out = append(out, candidate{kind: "place", start: i + 1, end: i + 1 + len(best.norms), lead: 1, pri: prioPlace,
				data: cdata{role: "place", ref: &ref}})
		}
	}
	return out
}
