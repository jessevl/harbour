// @file analysis.go
// @description The analysis of one message: it prepares the sentences, then runs the rules sentence by sentence (closed days, deadlines, arrive-by, events) and finishes with the message-wide steps (matching, arrive-by times, ordering).
//
// Rules 7 to 9 of the header in extract.go. An analysis is built for one message and thrown away.
package extract

import (
	"sort"
	"strings"
	"time"
)

// clauseInfo is a clause with what its verbs and subject say.
type clauseInfo struct {
	clause
	v          verbs
	neg        bool
	actors     []string // household people who act: the reader (asked) and the writer (first person)
	outsider   bool     // a first person from outside the household
	start, end int      // byte offsets in the sentence
}

// located is a finding with the sentence that gave it, for ordering.
type located struct {
	f          Finding
	sent, rank int
	seq        int
	hasWord    bool // the title came from an event word
}

var kindRank = map[string]int{KindEvent: 0, KindInvite: 1, KindIcs: 2}

type arriveCand struct {
	sent   int
	minute int
	date   *time.Time
}

type analysis struct {
	m      Message
	cx     *Context
	h      *household
	loc    *time.Location
	ref    time.Time
	refDay time.Time
	refMin int
	lang   string
	card   *Sender
	writer string // the household person who wrote it, or ""
	sents  []*sent
	cl     [][]clauseInfo
	subj   subjectInfo

	msgKids, senderKids []string
	senderHome          *PlaceRef
	recipientHome       *PlaceRef
	homeCue, comeCue    bool
	firstDated          int

	out         []*located
	events      []*located
	gave        map[int]bool // sentences that made an event or closed a day, for a closure without a date
	closureAt   map[int]bool // closure sentences: their times are no event's continuation
	releases    []time.Time
	arrives     []arriveCand
	lastNoTime  []*located
	lastNoTimeS int
}

func newAnalysis(m Message, cx *Context, h *household) *analysis {
	a := &analysis{m: m, cx: cx, h: h, loc: cx.Location(), gave: map[int]bool{}, closureAt: map[int]bool{}, lastNoTimeS: -10, firstDated: -1}
	a.ref = m.Date.In(a.loc)
	y, mo, d := a.ref.Date()
	a.refDay = day(y, mo, d)
	a.refMin = a.ref.Hour()*60 + a.ref.Minute()
	addr := strings.ToLower(m.From.Address)
	a.card = h.senders[addr]
	a.writer = h.byAddr[addr]
	text := cleanText(m.Text)
	a.subj = a.readSubject()
	a.buildSentences(splitSentences(text))
	a.lang = a.sentenceLanguage()
	a.senderKids = h.senderKids(a.card)
	a.senderHome = a.placeRef(a.cardHome(a.card))
	a.readMessage()
	return a
}

func (a *analysis) cardHome(c *Sender) string {
	if c != nil && c.Home != nil {
		return *c.Home
	}
	return ""
}

func (a *analysis) placeRef(ref string) *PlaceRef {
	if ref == "" {
		return nil
	}
	if p := a.h.places[ref]; p != nil {
		return &PlaceRef{Ref: ptr(p.Ref), Text: p.Name}
	}
	return nil
}

func (a *analysis) analyzeClauses(s *sent) []clauseInfo {
	var out []clauseInfo
	for _, c := range splitClauses(s.words) {
		if len(c.words) == 0 {
			continue
		}
		ci := clauseInfo{clause: c, v: c.verbs(), neg: c.negated(), start: c.words[0].start, end: c.words[len(c.words)-1].end}
		if a.h.bringsKid(c) {
			ci.v.drop, ci.v.other = true, true
		}
		if ci.v.any() && !ci.neg {
			if c.request() && a.cx.Me != "" {
				ci.actors = append(ci.actors, a.cx.Me)
			}
			if c.firstPerson() {
				if a.writer != "" {
					ci.actors = append(ci.actors, a.writer)
				} else {
					ci.outsider = true
				}
			}
		}
		out = append(out, ci)
	}
	return out
}

// readMessage collects what the whole message says: the children it names, the first dated sentence, home cues.
func (a *analysis) readMessage() {
	var kids []string
	for i, s := range a.sents {
		kids = append(kids, s.kids...)
		if a.firstDated < 0 {
			for _, d := range s.dates {
				if !d.past && !d.weekOf && !d.deadline {
					a.firstDated = i
					break
				}
			}
		}
		for i, w := range s.words {
			if w.fl&fHomeStart != 0 && !a.homeCue {
				for _, p := range homeCuePhrases {
					if hasPhraseAt(s.words, i, p) {
						a.homeCue = true
					}
				}
			}
			if w.fl&fCome != 0 && a.writer != "" && len(s.kids) > 0 {
				a.comeCue = true
			}
		}
	}
	a.msgKids = a.h.sorted(kids)
	if a.comeCue {
		for _, to := range a.m.To {
			if c := a.h.senders[strings.ToLower(to)]; c != nil && c.Home != nil {
				a.recipientHome = a.placeRef(*c.Home)
				break
			}
		}
	}
}

// hasPhraseAt reports whether the key sequence p stands in ws at index i.
func hasPhraseAt(ws []word, i int, p []string) bool {
	if i+len(p) > len(ws) {
		return false
	}
	for k := range p {
		if ws[i+k].kind != wWord || ws[i+k].key != p[k] {
			return false
		}
	}
	return true
}

// run applies the rules to every sentence and finishes the message.
func (a *analysis) run() {
	for i, s := range a.sents {
		if a.suppress(i, s) {
			continue
		}
		a.closure(i, s)
		a.deadlines(s)
		if a.arriveOnly(i, s) {
			continue
		}
		a.eventsOf(i, s)
	}
	a.finish()
}

// add records a finding made from sentence i.
func (a *analysis) add(i int, f Finding) *located {
	f.Message = a.m.ID
	l := &located{f: f, sent: i, rank: kindRank[f.Kind], seq: len(a.out)}
	a.out = append(a.out, l)
	return l
}

// forOf is the people a finding is for: the sentence's children, the message's, the sender's.
func (a *analysis) forOf(s *sent, extra ...string) []string {
	ids := s.kids
	if len(ids) == 0 {
		ids = a.msgKids
	}
	if len(ids) == 0 {
		ids = a.senderKids
	}
	return a.h.sorted(append(append([]string{}, ids...), extra...))
}

// freeDays are a sentence's day items that nothing has used: not past, not a "week of" date, not a deadline.
func (a *analysis) freeDays(s *sent) []*ditem {
	var out []*ditem
	for _, d := range s.dates {
		if d.used || d.past || d.weekOf || d.deadline {
			continue
		}
		out = append(out, d)
	}
	return out
}

// freeTimes are the times of a sentence that may start or end something.
func (a *analysis) freeTimes(s *sent) []*titem {
	var out []*titem
	for _, t := range s.times {
		if !t.ignored && !t.arrive && !t.allDay {
			out = append(out, t)
		}
	}
	return out
}

// suppress handles a clause that is somebody else's or negated: "Amber and I can drive on 4 and 18 November" releases the
// reader's car on those days and makes nothing; "I can't drive on Wednesday" makes nothing.
func (a *analysis) suppress(i int, s *sent) bool {
	hit, release := false, false
	for _, ci := range a.cl[i] {
		if ci.neg && a.negatedCue(ci) {
			hit = true
			continue
		}
		if ci.outsider && ci.v.any() {
			hit = true
			release = release || ci.v.drive
		}
	}
	if !hit {
		return false
	}
	for _, d := range a.freeDays(s) {
		if release {
			a.releases = append(a.releases, d.days...)
		}
		d.used = true
	}
	return true
}

// negatedCue reports a negated request or first person: only those cancel a cue.
func (a *analysis) negatedCue(ci clauseInfo) bool {
	return ci.request() || ci.firstPerson()
}

// finish runs the steps that need every sentence: matching, arrive-by times, order.
func (a *analysis) finish() {
	a.assignArrive()
	for _, l := range a.events {
		a.match(l)
		a.score(l)
	}
	sort.SliceStable(a.out, func(i, j int) bool {
		x, y := a.out[i], a.out[j]
		if x.sent != y.sent {
			return x.sent < y.sent
		}
		if x.rank != y.rank {
			return x.rank < y.rank
		}
		return x.seq < y.seq
	})
}
