// select.go: picks the spans. Candidates that need a partner are dropped (an until or term phrase without a repeat, a
// duration without a start time); the rest are taken longest first and then by priority (calendar phrase, place, repeat,
// date, time, person) without overlap. A second pass keeps one of each single-valued role, and a free-text place
// ("at the office") is added last, running to the next chosen span. Mirrors frontend/src/lib/when/select.ts.

package when

import "sort"

var singleRoles = set("date time duration repeat until term calendar place zone")

func prefilter(all []candidate) []candidate {
	hasRepeat, hasStart := false, false
	for _, c := range all {
		hasRepeat = hasRepeat || c.data.role == "repeat"
		hasStart = hasStart || (c.data.role == "time" && c.data.start >= 0)
	}
	out := make([]candidate, 0, len(all))
	for _, c := range all {
		switch c.data.role {
		case "until", "term":
			if !hasRepeat {
				continue
			}
		case "duration":
			if !hasStart {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

func take(n int, cands []candidate) []candidate {
	taken := make([]bool, n)
	sorted := append([]candidate(nil), cands...)
	sort.SliceStable(sorted, func(a, b int) bool {
		x, y := sorted[a], sorted[b]
		if lx, ly := x.end-x.start, y.end-y.start; lx != ly {
			return lx > ly
		}
		if x.pri != y.pri {
			return x.pri < y.pri
		}
		return x.start < y.start
	})
	var kept []candidate
	for _, c := range sorted {
		free := true
		for k := c.start - c.lead; k < c.end && free; k++ {
			free = !taken[k]
		}
		if !free {
			continue
		}
		for k := c.start - c.lead; k < c.end; k++ {
			taken[k] = true
		}
		kept = append(kept, c)
	}
	sort.SliceStable(kept, func(a, b int) bool { return kept[a].start < kept[b].start })
	return kept
}

func selectCandidates(e *env, all []candidate) []candidate {
	n := len(e.tokens)
	seen := map[string]bool{}
	var unique []candidate
	hasPlace := false
	for _, c := range take(n, prefilter(all)) {
		if singleRoles[c.data.role] {
			if seen[c.data.role] {
				continue
			}
			seen[c.data.role] = true
		}
		hasPlace = hasPlace || c.data.role == "place"
		unique = append(unique, c)
	}
	if hasPlace {
		return unique
	}
	taken := make([]bool, n)
	for _, c := range unique {
		for k := c.start - c.lead; k < c.end; k++ {
			taken[k] = true
		}
	}
	for i := 0; i < n; i++ {
		if taken[i] || !placeFreeConnectors[e.norm(i)] {
			continue
		}
		j := i + 1
		for j < n && !taken[j] {
			j++
		}
		if j == i+1 {
			continue
		}
		unique = append(unique, candidate{kind: "place", start: i + 1, end: j, lead: 1, pri: prioPlace, data: cdata{role: "place"}})
		break
	}
	sort.SliceStable(unique, func(a, b int) bool { return unique[a].start < unique[b].start })
	return unique
}
