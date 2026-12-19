// Package when reads a typed entry line such as "Football Tim every wed 16:45 to 18:15 at VV Parkland", in English,
// Dutch or both, and returns the title, who it is for, start and end, repeat, place, calendar,
// and the chip spans (UTF-16 offsets). It is the Go twin of frontend/src/lib/when; both run
// shared/when-vectors.json, and the rules are listed in the header of that index.ts.
//
// Rules the vectors fixed: time qualifiers and durations are inside time spans; place, for, with and met
// connectors are outside their spans and leave the title, as do "on"/"op" before a date; "at"/"om" before a number starts a
// time; "all day" is a time span; "tonight" is a date span that sets 19:00 around; an explicit "today" with a past time keeps
// today and warns past-time; calendar spans include their preposition; "family" as a word is everyone; "with" before a
// non-person stays in the title; "and"/"en" between weekdays joins weekdays; "tot" before a date is an until; the title can
// be empty; weeks start on Monday; "Oma" alone is neither person nor place; "thuis" without a connector is not a place.
// Priority at equal length: calendar phrase, place, repeat, date, time, person.
package when

import (
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Person is a household member the line can name.
type Person struct{ ID, Name, Role, Group string }

// Place is a known place.
type Place struct {
	Ref, Name string
	Aliases   []string
}

// Context is what a parse needs besides the text.
type Context struct {
	TZ     *time.Location
	Now    time.Time
	Author string
	People []Person
	Places []Place
	// Contacts are the people "with <name>" can match, for guests.
	Contacts []Contact
	// ViewStart is the first day (YYYY-MM-DD) of the week on screen. When that week is not the one holding today, a bare weekday ("wed 14:00") is read inside it; in the current week it stays the next occurrence. Empty means no week is on screen.
	ViewStart string
}

// Span is a chip span; Start and End are UTF-16 offsets, End exclusive.
type Span struct {
	Kind       string
	Start, End int
	Text       string
}

// Repeat is a parsed recurrence; Until is a date (YYYY-MM-DD) or empty.
type Repeat struct {
	RRule    string
	Until    string
	TermOnly bool
}

// PlaceRef is the place of an entry: Ref is nil for free text.
type PlaceRef struct {
	Ref  *string
	Text string
}

// Result is a parsed entry. Start and End are local wall-clock values ("2026-11-11T16:45:00", or a date when AllDay);
// empty means none.
type Result struct {
	Title, Start, End, TZID, Calendar, TimeHint string
	For                                         []string
	Guests                                      []Guest
	AllDay                                      bool
	Repeat                                      *Repeat
	Place                                       *PlaceRef
	Spans                                       []Span
	Warnings                                    []string
}

type env struct {
	text   string
	tokens []token
	ctx    Context
	today  int // local date of ctx.Now, days since 1970-01-01
	// view is the first day of the viewed week when it is not the current week, else -1<<30.
	view   int
	nowMin int // local minutes since midnight
	// typed is a typed entry line: a day and month with no year that passed in the last 45 days stays this year (mail keeps next year).
	typed bool
}

func (e *env) norm(i int) string {
	if i < 0 || i >= len(e.tokens) {
		return ""
	}
	return e.tokens[i].norm
}

func (e *env) kind(i int) tokKind {
	if i < 0 || i >= len(e.tokens) {
		return kPunct
	}
	return e.tokens[i].kind
}

func (e *env) txt(i int) string {
	if i < 0 || i >= len(e.tokens) {
		return ""
	}
	return e.tokens[i].text
}

var spaces = regexp.MustCompile(`[\s\p{Z}\x{0B}\x{FEFF}]+`)

// Parse reads one entry line.
func Parse(text string, c Context) Result {
	// Guests first: their words are blanked, so the matchers and the title never see them.
	found := findGuests(text, c)
	tokens := tokenize(found.masked)
	loc := c.TZ
	if loc == nil {
		loc = time.UTC
	}
	now := c.Now.In(loc)
	y, m, d := now.Date()
	e := &env{text: found.masked, tokens: tokens, ctx: c, today: daysFromCivil(y, int(m), d), nowMin: now.Hour()*60 + now.Minute(), typed: true}
	e.view = viewedWeek(c.ViewStart, e.today)
	var all []candidate
	all = append(all, matchCalendars(e)...)
	all = append(all, matchPeople(e)...)
	all = append(all, matchPlaces(e)...)
	all = append(all, matchRepeats(e)...)
	all = append(all, matchDates(e)...)
	all = append(all, matchTimes(e)...)
	all = append(all, matchZones(e)...)
	sel := selectCandidates(e, all)

	units := utf16Offsets(text)
	spans := make([]Span, 0, len(sel))
	for _, cand := range sel {
		start := tokens[cand.start].start
		end := tokens[cand.end-1].end
		spans = append(spans, Span{Kind: cand.kind, Start: units[start], End: units[end], Text: text[start:end]})
	}
	for _, g := range found.spans {
		spans = append(spans, Span{Kind: "guest", Start: units[g.start], End: units[g.end], Text: text[g.start:g.end]})
	}
	sort.SliceStable(spans, func(a, b int) bool { return spans[a].Start < spans[b].Start })
	r := derive(e, sel)
	r.Title = buildTitle(e, sel)
	r.Guests = found.guests
	r.Spans = spans
	return r
}

func buildTitle(e *env, sel []candidate) string {
	gone := make([]bool, len(e.tokens))
	for _, c := range sel {
		for k := c.start - c.lead; k < c.end; k++ {
			gone[k] = true
		}
		before := c.start - 1
		if c.data.role == "date" && before >= 0 && !gone[before] && dateConnectors[e.norm(before)] {
			gone[before] = true
		}
	}
	var b strings.Builder
	cursor := 0
	for i, t := range e.tokens {
		if !gone[i] {
			continue
		}
		b.WriteString(e.text[cursor:t.start])
		cursor = t.end
	}
	b.WriteString(e.text[cursor:])
	title := strings.TrimSpace(spaces.ReplaceAllString(b.String(), " "))
	first, size := utf8.DecodeRuneInString(title)
	if size > 0 && first != utf8.RuneError && unicode.IsLetter(first) {
		if up := unicode.ToUpper(first); utf8.RuneLen(up) > 0 {
			return string(up) + title[size:]
		}
	}
	return title
}
