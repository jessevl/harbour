// @file filter.go
// @description The filters of calendar-query and addressbook-query: parsing C:filter and CR:filter, text matching with the two collations, and evaluation over a parsed tree.
// Used by: query_cal.go, query_card.go.
//
// Filters run over the tree the viewer sees (redacted for a lower level), never the stored one, so a text-match cannot
// find what the viewer is not shown. Recurring events are matched through `recur`: with a time-range on VEVENT the
// candidates are the components of the instances overlapping the range, overrides included.
package dav

import (
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/dav/davxml"
	"harbour/internal/recur"
)

const maxExpand = 1000

type timeRange struct {
	start, end time.Time
	hasStart   bool
	hasEnd     bool
}

// bounds returns the range with open ends filled in.
func (t *timeRange) bounds() (time.Time, time.Time) {
	from, to := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC), recur.Unbounded
	if t.hasStart {
		from = t.start
	}
	if t.hasEnd {
		to = t.end
	}
	return from, to
}

func parseUTC(s string) (time.Time, bool) {
	t, err := time.Parse("20060102T150405Z", strings.TrimSpace(s))
	return t, err == nil
}

func parseTimeRange(e *davxml.Elem) (*timeRange, bool) {
	tr := &timeRange{}
	var ok bool
	if v := e.Attr("start"); v != "" {
		if tr.start, ok = parseUTC(v); !ok {
			return nil, false
		}
		tr.hasStart = true
	}
	if v := e.Attr("end"); v != "" {
		if tr.end, ok = parseUTC(v); !ok {
			return nil, false
		}
		tr.hasEnd = true
	}
	if !tr.hasStart && !tr.hasEnd {
		return nil, false
	}
	return tr, true
}

type textMatch struct {
	value     string
	collation string
	negate    bool
	matchType string // contains, equals, starts-with, ends-with
}

func parseTextMatch(e *davxml.Elem) textMatch {
	tm := textMatch{value: e.Text, collation: e.Attr("collation"), negate: e.Attr("negate-condition") == "yes", matchType: e.Attr("match-type")}
	if tm.matchType == "" {
		tm.matchType = "contains"
	}
	return tm
}

func fold(s, collation string) string {
	switch collation {
	case "i;octet":
		return s
	case "i;unicode-casemap":
		return strings.ToLower(s)
	default: // i;ascii-casemap is the default
		return strings.Map(func(r rune) rune {
			if r >= 'A' && r <= 'Z' {
				return r + 32
			}
			return r
		}, s)
	}
}

// matches reports whether any candidate satisfies the text-match, taking negate-condition into account.
func (tm textMatch) matches(cands []string) bool {
	want := fold(tm.value, tm.collation)
	hit := false
	for _, c := range cands {
		c = fold(c, tm.collation)
		var ok bool
		switch tm.matchType {
		case "equals":
			ok = c == want
		case "starts-with":
			ok = strings.HasPrefix(c, want)
		case "ends-with":
			ok = strings.HasSuffix(c, want)
		default:
			ok = strings.Contains(c, want)
		}
		if ok {
			hit = true
			break
		}
	}
	return hit != tm.negate
}

// lineTexts are the strings a text-match is tried against for a line: the whole unescaped value, and for structured
// values (N, ADR, ORG) the parts and the parts joined by a space.
func lineTexts(l *contentline.Line) []string {
	whole := contentline.Unescape(l.Value)
	out := []string{whole}
	if strings.Contains(l.Value, ";") {
		parts := contentline.SplitEscaped(l.Value, ';')
		var nonEmpty []string
		for _, p := range parts {
			p = contentline.Unescape(p)
			out = append(out, p)
			if p != "" {
				nonEmpty = append(nonEmpty, p)
			}
		}
		out = append(out, strings.Join(nonEmpty, " "))
	}
	return out
}

type paramFilter struct {
	name       string
	notDefined bool
	text       *textMatch
}

type propFilter struct {
	name       string
	notDefined bool
	test       string // card filters: anyof (default) or allof over the conditions
	texts      []textMatch
	tr         *timeRange
	params     []paramFilter
}

type compFilter struct {
	name       string
	notDefined bool
	tr         *timeRange
	props      []propFilter
	comps      []compFilter
}

func parseParamFilter(e *davxml.Elem) paramFilter {
	pf := paramFilter{name: strings.ToUpper(e.Attr("name")), notDefined: e.Child(davxml.C("is-not-defined")) != nil || e.Child(davxml.CR("is-not-defined")) != nil}
	for _, n := range []davxml.Name{davxml.C("text-match"), davxml.CR("text-match")} {
		if t := e.Child(n); t != nil {
			tm := parseTextMatch(t)
			pf.text = &tm
		}
	}
	return pf
}

func parsePropFilter(e *davxml.Elem, card bool) (propFilter, bool) {
	ns := davxml.C
	if card {
		ns = davxml.CR
	}
	pf := propFilter{name: strings.ToUpper(e.Attr("name")), notDefined: e.Child(ns("is-not-defined")) != nil, test: e.Attr("test")}
	if pf.name == "" {
		return pf, false
	}
	for _, t := range e.Children(ns("text-match")) {
		pf.texts = append(pf.texts, parseTextMatch(t))
	}
	if t := e.Child(ns("time-range")); t != nil {
		tr, ok := parseTimeRange(t)
		if !ok {
			return pf, false
		}
		pf.tr = tr
	}
	for _, p := range e.Children(ns("param-filter")) {
		pf.params = append(pf.params, parseParamFilter(p))
	}
	return pf, true
}

func parseCompFilter(e *davxml.Elem) (compFilter, bool) {
	cf := compFilter{name: strings.ToUpper(e.Attr("name")), notDefined: e.Child(davxml.C("is-not-defined")) != nil}
	if cf.name == "" {
		return cf, false
	}
	if t := e.Child(davxml.C("time-range")); t != nil {
		tr, ok := parseTimeRange(t)
		if !ok {
			return cf, false
		}
		cf.tr = tr
	}
	for _, p := range e.Children(davxml.C("prop-filter")) {
		pf, ok := parsePropFilter(p, false)
		if !ok {
			return cf, false
		}
		cf.props = append(cf.props, pf)
	}
	for _, c := range e.Children(davxml.C("comp-filter")) {
		sub, ok := parseCompFilter(c)
		if !ok {
			return cf, false
		}
		cf.comps = append(cf.comps, sub)
	}
	return cf, true
}

// matchCtx carries what evaluation needs besides the tree.
type matchCtx struct {
	display   *time.Location
	closedDay func(recur.Date) bool
	root      *contentline.Component
}

func (pf propFilter) matchLines(mc *matchCtx, c *contentline.Component) bool {
	lines := c.All(pf.name)
	if pf.notDefined {
		return len(lines) == 0
	}
	if len(lines) == 0 {
		return false
	}
	for _, l := range lines {
		if pf.matchLine(mc, l) {
			return true
		}
	}
	return false
}

// matchLine tests one line against the conditions of the filter (anyof by default; calendar filters have all of them).
func (pf propFilter) matchLine(mc *matchCtx, l *contentline.Line) bool {
	var results []bool
	for _, t := range pf.texts {
		results = append(results, t.matches(lineTexts(l)))
	}
	if pf.tr != nil {
		ok := false
		if ts, _, _, err := recur.DateTime(l, mc.root, mc.display); err == nil {
			from, to := pf.tr.bounds()
			for _, t := range ts {
				if !t.Before(from) && t.Before(to) {
					ok = true
				}
			}
		}
		results = append(results, ok)
	}
	for _, p := range pf.params {
		vals := l.ParamValues(p.name)
		_, has := l.Param(p.name)
		switch {
		case p.notDefined:
			results = append(results, !has)
		case !has:
			results = append(results, false)
		case p.text == nil:
			results = append(results, true)
		default:
			results = append(results, p.text.matches(vals))
		}
	}
	if len(results) == 0 {
		return true
	}
	all := pf.test == "allof"
	for _, r := range results {
		if all && !r {
			return false
		}
		if !all && r {
			return true
		}
	}
	return all
}

// matchComp tests a component against the filter's property and sub-component conditions.
func (cf compFilter) matchComp(mc *matchCtx, c *contentline.Component) bool {
	for _, pf := range cf.props {
		if !pf.matchLines(mc, c) {
			return false
		}
	}
	for _, sub := range cf.comps {
		cands := c.Find(sub.name)
		if sub.notDefined {
			if len(cands) > 0 {
				return false
			}
			continue
		}
		if sub.tr != nil && c.Name == "VCALENDAR" && sub.name == "VEVENT" {
			cands = instanceComponents(mc, c, sub.tr)
		}
		ok := false
		for _, cand := range cands {
			if sub.matchComp(mc, cand) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// instanceComponents are the components that stand for the instances overlapping the range.
func instanceComponents(mc *matchCtx, root *contentline.Component, tr *timeRange) []*contentline.Component {
	from, to := tr.bounds()
	insts, err := recur.Expand(root, recur.Options{From: from, To: to, Display: mc.display, ClosedDay: mc.closedDay, MaxInstances: maxExpand})
	if err != nil {
		return nil
	}
	var out []*contentline.Component
	seen := map[*contentline.Component]bool{}
	for _, in := range insts {
		if !seen[in.Component] {
			seen[in.Component] = true
			out = append(out, in.Component)
		}
	}
	return out
}

// matchRoot tests a whole object against a top-level comp-filter (name VCALENDAR).
func (cf compFilter) matchRoot(mc *matchCtx, root *contentline.Component) bool {
	if cf.name != root.Name {
		return cf.notDefined
	}
	if cf.notDefined {
		return false
	}
	mc.root = root
	return cf.matchComp(mc, root)
}
