// @file inputs.go
// @description The engine's inputs and the index built from them for one query: lookups by id, household order, the
// helper groups, and the overrides (the stored ones plus the covers that answered gap asks have made).
// The engine is pure: no database, no clock (today is an input), no I/O.
// Used by: every query of the package.
package engine

import (
	"sort"

	"harbour/internal/care/kinds"
	"harbour/internal/care/model"
)

// maxScanDays caps every loop over dates, so a stray input cannot make a query run away.
const maxScanDays = 400

// Inputs is everything a query reads. The JSON tags are the field names of shared/care-vectors.json, so its cases decode
// straight into Inputs. Events are the adults' busy events already reduced to the viewer's level.
type Inputs struct {
	Zone         string                `json:"zone"`
	Day          model.DaySpec         `json:"day"`
	Today        model.Date            `json:"-"`
	People       []model.Person        `json:"people"`
	Children     []string              `json:"children"`
	TermCalendar []model.Range         `json:"termCalendar"`
	Places       []model.Place         `json:"places"`
	Homes        []model.Home          `json:"homes"`
	Rules        []model.Rule          `json:"rules"`
	Overrides    []model.Override      `json:"overrides"`
	Closures     []model.Closure       `json:"closures"`
	Handoffs     []model.StoredHandoff `json:"handoffs"`
	Marks        []model.Mark          `json:"marks"`
	HelperAway   []model.Away          `json:"helperAway"`
	Asks         []model.Ask           `json:"asks"`
	Events       []model.BusyEvent     `json:"events"`
}

// index holds what a query looks up repeatedly. It is built once per call of the package's functions.
type index struct {
	in        *Inputs
	pos       map[string]int
	person    map[string]*model.Person
	place     map[string]*model.Place
	rules     []*model.Rule // not drafts
	ruleByID  map[string]*model.Rule
	children  []string
	overrides []model.Override
	ovByDate  map[model.Date][]int
	askByID   map[string]*model.Ask
	marks     map[string]model.Mark
	groups    [][]string
	days      map[dayKey]*childDay
	whole     map[model.Date]*dayData
}

type dayKey struct {
	child string
	date  model.Date
}

func newIndex(in *Inputs) *index {
	ix := &index{
		in:       in,
		pos:      map[string]int{},
		person:   map[string]*model.Person{},
		place:    map[string]*model.Place{},
		ruleByID: map[string]*model.Rule{},
		ovByDate: map[model.Date][]int{},
		askByID:  map[string]*model.Ask{},
		marks:    map[string]model.Mark{},
		days:     map[dayKey]*childDay{},
		whole:    map[model.Date]*dayData{},
	}
	for i := range in.People {
		p := &in.People[i]
		ix.pos[p.ID] = i
		ix.person[p.ID] = p
	}
	for i := range in.Places {
		ix.place[in.Places[i].ID] = &in.Places[i]
	}
	for i := range in.Rules {
		r := &in.Rules[i]
		ix.ruleByID[r.ID] = r
		if !r.Draft {
			ix.rules = append(ix.rules, r)
		}
	}
	for i := range in.Asks {
		ix.askByID[in.Asks[i].ID] = &in.Asks[i]
	}
	for _, m := range in.Marks {
		ix.marks[m.Leg] = m
	}
	ix.overrides = append(ix.overrides, in.Overrides...)
	for i, o := range ix.overrides {
		ix.ovByDate[o.Date] = append(ix.ovByDate[o.Date], i)
	}
	ix.children = ix.childList()
	ix.groups = ix.helperGroups()
	return ix
}

// order is the household position of a person; unknown ids sort after everyone, by id.
func (ix *index) order(id string) int {
	if p, ok := ix.pos[id]; ok {
		return p
	}
	return len(ix.pos) + 1
}

func (ix *index) sortByHousehold(ids []string) {
	sort.SliceStable(ids, func(i, j int) bool {
		oi, oj := ix.order(ids[i]), ix.order(ids[j])
		if oi != oj {
			return oi < oj
		}
		return ids[i] < ids[j]
	})
}

// childList is the children who need care: the settings' children and every child with a rule or override, in household order.
func (ix *index) childList() []string {
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, c := range ix.in.Children {
		add(c)
	}
	for _, r := range ix.rules {
		add(r.Child)
	}
	for _, o := range ix.overrides {
		add(o.Child)
	}
	ix.sortByHousehold(out)
	return out
}

// isHelperKind reports whether the kind is given by helpers.
func isHelperKind(kind string) bool {
	k, ok := kinds.Lookup(kind)
	return ok && k.At == "helpers"
}

// isPlaceKind reports whether the kind happens at a place.
func isPlaceKind(kind string) bool { return kinds.IsPlaceKind(kind) }

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func containsInt(list []int, n int) bool {
	for _, v := range list {
		if v == n {
			return true
		}
	}
	return false
}

func unionHalves(a, b []string) []string {
	out := make([]string, 0, 2)
	for _, h := range []string{model.HalfAM, model.HalfPM} {
		if contains(a, h) || contains(b, h) {
			out = append(out, h)
		}
	}
	return out
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, v := range a {
		if !contains(b, v) {
			return false
		}
	}
	return true
}

func intersects(a, b []string) bool {
	for _, v := range a {
		if contains(b, v) {
			return true
		}
	}
	return false
}

func copyStrings(in []string) []string {
	out := make([]string, len(in))
	copy(out, in)
	return out
}

// helperGroups lists the groups of helpers who share rules ("Oma and Opa"): every distinct set of people on a helper
// block of a rule, an override or a proposal, in order of first appearance, then each remaining helper on their own.
func (ix *index) helperGroups() [][]string {
	var groups [][]string
	add := func(people []string) {
		if len(people) == 0 {
			return
		}
		for _, g := range groups {
			if sameSet(g, people) {
				return
			}
		}
		groups = append(groups, copyStrings(people))
	}
	for _, r := range ix.rules {
		if isHelperKind(r.Kind) {
			add(r.People)
		}
	}
	for _, o := range ix.overrides {
		if o.Block != nil && isHelperKind(o.Block.Kind) {
			add(o.Block.People)
		}
	}
	for _, p := range ix.in.People {
		if p.Role != model.RoleContact {
			continue
		}
		in := false
		for _, g := range groups {
			if contains(g, p.ID) {
				in = true
			}
		}
		if !in {
			add([]string{p.ID})
		}
	}
	return groups
}

// groupOf finds the group of helpers a block or rule with these people belongs to: the identical set, else the first group holding them all.
func (ix *index) groupOf(people []string) int {
	for i, g := range ix.groups {
		if sameSet(g, people) {
			return i
		}
	}
	for i, g := range ix.groups {
		all := len(people) > 0
		for _, p := range people {
			if !contains(g, p) {
				all = false
			}
		}
		if all {
			return i
		}
	}
	return -1
}

// weekdays is the care weekdays of the settings, in order.
func (ix *index) weekdays() []int {
	if len(ix.in.Day.Weekdays) > 0 {
		return ix.in.Day.Weekdays
	}
	return []int{1, 2, 3, 4, 5}
}

func (ix *index) isCareWeekday(d model.Date) bool { return containsInt(ix.weekdays(), d.Weekday()) }

// name is a person's name for words the engine builds; ids unknown to the household stand for themselves.
func (ix *index) name(id string) string {
	if p, ok := ix.person[id]; ok && p.Name != "" {
		return p.Name
	}
	return id
}

// isAdult reports whether the person is an adult of the household.
func (ix *index) isAdult(id string) bool {
	p, ok := ix.person[id]
	return ok && p.Role == model.RoleAdult
}

func (ix *index) isHelper(id string) bool {
	p, ok := ix.person[id]
	return ok && p.Role == model.RoleContact
}
