// @file search.go
// @description GET /api/calendar/search and the With us lookup: full-text search over the events the viewer may see (upcoming, past or all, from a day to a day, a page at a time), and the instances linked to a card.
// Used by: routes.go, internal/contacts (With us).
package calendar

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/visibility"
)

// SearchHit is an object with its next instance, and for a search of the past its last one.
type SearchHit struct {
	Object ObjectJSON    `json:"object"`
	Next   *InstanceJSON `json:"next"`
	Last   *InstanceJSON `json:"last"`
}

// SearchAnswer is a page of hits and the cursor of the next page ("" at the end).
type SearchAnswer struct {
	Hits []SearchHit `json:"hits"`
	Next string      `json:"next"`
}

// SearchParams is what a search asks for. When is "upcoming", "past" or "all" (the default); From and To, when set,
// keep only events with an instance in [From, To). Cursor is the one the previous page returned.
type SearchParams struct {
	Q        string
	When     string
	From, To time.Time
	Limit    int
	Cursor   string
}

// searchPool is how many matches (best first) a search looks at before it orders them by time: a search the page
// cannot finish within it ends there.
const searchPool = 500

// searchReach is how far ahead a search with no end looks for the next instance, as it always did.
const searchReach = 400 * 24 * time.Hour

var wordRe = regexp.MustCompile(`[\p{L}\p{N}]+`)

// matchesSummary reports whether every word of the query starts a word of the summary.
func matchesSummary(summary, q string) bool {
	have := wordRe.FindAllString(strings.ToLower(summary), -1)
	for _, w := range wordRe.FindAllString(strings.ToLower(q), -1) {
		ok := false
		for _, h := range have {
			ok = ok || strings.HasPrefix(h, w)
		}
		if !ok {
			return false
		}
	}
	return true
}

// firstLive is the first instance that is not cancelled; lastLive the last.
func firstLive(insts []InstanceJSON) *InstanceJSON {
	for i := range insts {
		if !insts[i].cancelled {
			return &insts[i]
		}
	}
	return nil
}

func lastLive(insts []InstanceJSON) *InstanceJSON {
	for i := len(insts) - 1; i >= 0; i-- {
		if !insts[i].cancelled {
			return &insts[i]
		}
	}
	return nil
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// Search finds events by words. Summaries are searched at Titles and above, descriptions and locations at Everything.
// "upcoming" lists what has an instance still to come, soonest first; "past" what had one, latest first, each with its
// last instance; "all" keeps the best match first. A page holds up to 100 hits.
func (s *Service) Search(ctx context.Context, v visibility.Viewer, p SearchParams) (SearchAnswer, error) {
	empty := SearchAnswer{Hits: []SearchHit{}}
	limit := p.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := 0
	if p.Cursor != "" {
		n, err := strconv.Atoi(p.Cursor)
		if err != nil || n < 0 {
			return empty, &RangeError{"cursor", "is not a cursor from this search"}
		}
		offset = n
	}
	when := p.When
	switch when {
	case "":
		when = "all"
	case "upcoming", "past", "all":
	default:
		return empty, &RangeError{"when", "is upcoming, past or all"}
	}
	f, err := s.facts()
	if err != nil {
		return empty, err
	}
	colls, err := s.calendars(ctx, v)
	if err != nil {
		return empty, err
	}
	byID := map[string]view{}
	var ids []string
	for _, c := range colls {
		if c.C.Computed == "" && c.Level >= visibility.Titles {
			byID[c.C.ID] = c
			ids = append(ids, c.C.ID)
		}
	}
	now := Now().In(f.TZ)
	// The span the objects must have something in, and where the next and last instances are looked for.
	from, to := p.From, p.To
	ahead := func(t time.Time) time.Time { return later(t, now) }
	switch when {
	case "upcoming":
		from = ahead(from)
	case "past":
		if to.IsZero() || to.After(now) {
			to = now
		}
	}
	objs, err := s.store.SearchBetween(ctx, ids, p.Q, searchPool, from, to)
	if err != nil {
		return empty, err
	}
	bounded := !p.From.IsZero() || !p.To.IsZero()
	out := []SearchHit{}
	closed := s.closedDays(ctx, f)
	for _, o := range objs {
		cv := byID[o.Collection]
		lvl := s.vis.ObjectLevel(v, &cv.C, cv.Level, o.Index)
		if lvl < visibility.Titles || (lvl == visibility.Titles && !matchesSummary(o.Index.Summary, p.Q)) {
			continue
		}
		root, err := contentline.Parse(o.Data)
		if err != nil {
			continue
		}
		ov := objectView{Obj: o, Coll: cv, Level: lvl}
		oj, err := s.objectJSON(v, ov, root, f.TZ)
		if err != nil {
			continue
		}
		hit := SearchHit{Object: oj}
		if when != "past" {
			lo, hi := ahead(p.From), p.To
			if hi.IsZero() {
				hi = now.Add(searchReach)
			}
			if lo.Before(hi) {
				if insts, err := s.expand(v, f, ov, root, lo, hi, f.TZ, closed); err == nil {
					hit.Next = firstLive(insts)
				}
			}
		}
		if when != "upcoming" {
			lo, hi := p.From, p.To
			if hi.IsZero() || hi.After(now) {
				hi = now
			}
			if lo.IsZero() {
				lo = o.Index.RangeStart
				if lo.IsZero() || lo.Before(now.AddDate(-20, 0, 0)) {
					lo = now.AddDate(-20, 0, 0)
				}
			}
			if lo.Before(hi) {
				if insts, err := s.expand(v, f, ov, root, lo, hi, f.TZ, closed); err == nil {
					hit.Last = lastLive(insts)
				}
			}
		}
		// A search of one kind of time lists only what has an instance of it; "all" keeps every match unless it is bounded.
		if (when == "upcoming" && hit.Next == nil) || (when == "past" && hit.Last == nil) || (when == "all" && bounded && hit.Next == nil && hit.Last == nil) {
			continue
		}
		out = append(out, hit)
	}
	switch when {
	case "upcoming":
		sort.SliceStable(out, func(i, j int) bool { return out[i].Next.start.Before(out[j].Next.start) })
	case "past":
		sort.SliceStable(out, func(i, j int) bool { return out[i].Last.start.After(out[j].Last.start) })
	}
	if offset >= len(out) {
		return empty, nil
	}
	ans := SearchAnswer{Hits: out[offset:]}
	if len(ans.Hits) > limit {
		ans.Hits = ans.Hits[:limit]
		ans.Next = strconv.Itoa(offset + limit)
	}
	return ans, nil
}

// InstancesForPlace lists the instances in [from, to) whose place is one of the card UIDs, or that have an attendee with one of the emails, as the viewer may see them.
func (s *Service) InstancesForPlace(ctx context.Context, v visibility.Viewer, cardUIDs []string, emails []string, from, to time.Time, limit int) ([]InstanceJSON, error) {
	f, err := s.facts()
	if err != nil {
		return nil, err
	}
	colls, err := s.calendars(ctx, v)
	if err != nil {
		return nil, err
	}
	byID := map[string]view{}
	for _, c := range colls {
		byID[c.C.ID] = c
	}
	seen := map[string]bool{}
	var cand []string // object ids
	for _, uid := range cardUIDs {
		objs, err := s.store.ByPlace(ctx, uid)
		if err != nil {
			return nil, err
		}
		for _, o := range objs {
			if _, ok := byID[o.Collection]; ok && !seen[o.ID] {
				seen[o.ID] = true
				cand = append(cand, o.ID)
			}
		}
	}
	want := map[string]bool{}
	for _, e := range emails {
		if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
			want[e] = true
		}
	}
	if len(want) > 0 {
		wins, err := s.loadWindow(ctx, v, f, colls, from, to, f.TZ)
		if err != nil {
			return nil, err
		}
		for _, w := range wins {
			if seen[w.OV.Obj.ID] || w.OV.Level < visibility.Everything {
				continue
			}
			if m, _, err := readMaster(w.Root, f); err == nil {
				for _, a := range m.Attendees {
					if want[strings.ToLower(a.Email)] {
						seen[w.OV.Obj.ID] = true
						cand = append(cand, w.OV.Obj.ID)
						break
					}
				}
			}
		}
	}
	closed := s.closedDays(ctx, f)
	var out []InstanceJSON
	for _, id := range cand {
		ov, ok, err := s.openObject(ctx, v, id)
		// A place is only shown at Everything, so below it "this event is at that card" is itself a secret.
		if err != nil || !ok || ov.Level < visibility.Everything {
			continue
		}
		root, err := contentline.Parse(ov.Obj.Data)
		if err != nil {
			continue
		}
		insts, err := s.expand(v, f, ov, root, from, to, f.TZ, closed)
		if err != nil {
			continue
		}
		for _, in := range insts {
			if !in.cancelled && in.Level == visibility.Everything.String() { // an override can be private on its own
				out = append(out, in)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].start.Before(out[j].start) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []InstanceJSON{}
	}
	return out, nil
}
