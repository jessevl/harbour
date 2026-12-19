// match_people.go: who an entry is for: household names (also as possessives, "Tim's"), names joined by and/en/comma,
// group words ("group 5", "groep 5" are the kids of that group), "the kids", and everyone ("family" as a word, even first,
// "iedereen", "het gezin"). The connectors with/met and for/voor stay outside the span and leave the title with it; "with"
// adds the author. A connector before something that is not a person is left in the title. Mirrors
// frontend/src/lib/when/match/people.ts.

package when

type personName struct {
	id    string
	norms []string
}

func nameTokens(e *env) []personName {
	out := make([]personName, 0, len(e.ctx.People))
	for _, p := range e.ctx.People {
		var norms []string
		for _, t := range tokenize(p.Name) {
			norms = append(norms, t.norm)
		}
		out = append(out, personName{p.ID, norms})
	}
	return out
}

// nameAt reads one name (possibly several tokens) at i; the last token may carry a possessive 's.
func nameAt(e *env, names []personName, i int) (end int, id string, ok bool) {
	for _, p := range names {
		if len(p.norms) == 0 {
			continue
		}
		match := true
		for k, w := range p.norms {
			have := e.norm(i + k)
			match = match && (have == w || (k == len(p.norms)-1 && (have == w+"'s" || have == w+"'")))
		}
		if match {
			return i + len(p.norms), p.id, true
		}
	}
	return 0, "", false
}

func peopleAt(e *env, names []personName, i int) (end int, ids []string, ok bool) {
	w := e.norm(i)
	if groupWords[w] && e.kind(i+1) == kNumber {
		g := fold(e.txt(i + 1))
		for _, p := range e.ctx.People {
			if p.Group != "" && fold(p.Group) == g {
				ids = append(ids, p.ID)
			}
		}
		return i + 2, ids, len(ids) > 0
	}
	det := 0
	if determiners[w] {
		det = 1
	}
	head := e.norm(i + det)
	if kidsWords[head] {
		for _, p := range e.ctx.People {
			if p.Role == "kid" {
				ids = append(ids, p.ID)
			}
		}
		return i + det + 1, ids, len(ids) > 0
	}
	if everyoneWords[head] && !calendarWords[e.norm(i+det+1)] {
		for _, p := range e.ctx.People {
			ids = append(ids, p.ID)
		}
		return i + det + 1, ids, true
	}
	end, first, found := nameAt(e, names, i)
	if !found {
		return 0, nil, false
	}
	ids = []string{first}
	for andWords[e.norm(end)] {
		next, id, more := nameAt(e, names, end+1)
		if !more {
			break
		}
		dup := false
		for _, x := range ids {
			dup = dup || x == id
		}
		if !dup {
			ids = append(ids, id)
		}
		end = next
	}
	return end, ids, true
}

func matchPeople(e *env) []candidate {
	var out []candidate
	names := nameTokens(e)
	i := 0
	for i < len(e.tokens) {
		w := e.norm(i)
		isWith := withWords[w]
		if isWith || forWords[w] {
			if end, ids, ok := peopleAt(e, names, i+1); ok {
				out = append(out, candidate{kind: "for", start: i + 1, end: end, lead: 1, pri: prioFor, data: cdata{role: "for", ids: ids, withAuthor: isWith}})
				i = end
				continue
			}
		}
		if end, ids, ok := peopleAt(e, names, i); ok {
			out = append(out, candidate{kind: "for", start: i, end: end, pri: prioFor, data: cdata{role: "for", ids: ids}})
			i = end
			continue
		}
		i++
	}
	return out
}
