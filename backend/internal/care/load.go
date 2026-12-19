// @file load.go
// @description The loader: builds the engine's Inputs for a window of dates from the care tables, the household's people and settings, the term and places' calendars (closed days; a built-in school holidays list as the term calendar gives its holidays), the Family book's homes and the adults' busy events at the viewer's level.
// Used by: every read and write handler.
//
// Rules are read when they overlap the window; rows dated in it by date; the places' closed days are merged into
// Place.Closed.Days; events arrive already reduced to the viewer's level, so the engine's viewer arguments are unused.
// Hot queries use bound parameters on indexed columns (query-plan test in load_test.go).
package care

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore/vcard"
	"harbour/internal/care/engine"
	"harbour/internal/care/model"
	"harbour/internal/contentline"
	"harbour/internal/holidays"
	"harbour/internal/household"
	"harbour/internal/recur"
)

// Settings are the care settings: the care day, the children who need care, and the household's term calendar.
type Settings struct {
	Day          model.DaySpec `json:"day"`
	Children     []string      `json:"children"`
	TermCalendar string        `json:"termCalendar"`
}

var defaultDay = model.DaySpec{Start: "08:00", Midday: "12:30", End: "18:00", Weekdays: []int{1, 2, 3, 4, 5}}

// World is the loaded inputs with the household facts around them.
type World struct {
	In       *engine.Inputs
	Zone     *time.Location
	Today    model.Date
	Settings Settings
	Records  []*core.Record // the household's people, in order
	Person   map[string]*core.Record
	// Contacts are the Family-book cards the rows name (contacts.go), by card UID.
	Contacts map[string]model.Person
}

func (w *World) role(id string) string {
	if r := w.Person[id]; r != nil {
		return r.GetString("role")
	}
	if _, ok := w.Contacts[id]; ok {
		return model.RoleContact
	}
	return ""
}

// readSettings reads the care settings from the household row.
func (s *Service) readSettings() (Settings, *core.Record, error) {
	h, err := household.Get(s.app)
	if err != nil {
		return Settings{}, nil, fmt.Errorf("read household: %w", err)
	}
	set := Settings{Day: defaultDay, Children: []string{}}
	var raw struct {
		Care struct {
			Day      *model.DaySpec `json:"day"`
			Children []string       `json:"children"`
		} `json:"care"`
		TermCalendar string `json:"termCalendar"`
	}
	if text := h.GetString("settings"); text != "" {
		_ = json.Unmarshal([]byte(text), &raw) // unreadable settings mean the defaults
	}
	if raw.Care.Day != nil {
		set.Day = *raw.Care.Day
	}
	if raw.Care.Children != nil {
		set.Children = raw.Care.Children
	}
	set.TermCalendar = raw.TermCalendar
	return set, h, nil
}

func (s *Service) zone(h *core.Record) *time.Location {
	if tz, err := time.LoadLocation(h.GetString("timeZone")); err == nil && h.GetString("timeZone") != "" {
		return tz
	}
	return time.UTC
}

// shortName is the first word of a name: "Oma Rie" is "Oma".
func shortName(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return name
}

// load builds the inputs for [from, to]. viewer is the caller whose level the busy events are read at (nil: none).
// The plan's handoff events are read back from the calendar as the days' handoffs (planoverlay.go).
func (s *Service) load(ctx context.Context, viewer *core.Record, from, to model.Date) (*World, error) {
	w, err := s.loadBase(ctx, viewer, from, to)
	if err != nil {
		return nil, err
	}
	if err := s.overlayPlan(ctx, w, from, to); err != nil {
		return nil, err
	}
	return w, nil
}

// loadBase reads the world from the care tables alone.
func (s *Service) loadBase(ctx context.Context, viewer *core.Record, from, to model.Date) (*World, error) {
	set, h, err := s.readSettings()
	if err != nil {
		return nil, err
	}
	zone := s.zone(h)
	w := &World{Zone: zone, Today: model.DateOf(s.deps.Now().In(zone)), Settings: set, Person: map[string]*core.Record{}}
	in := &engine.Inputs{Zone: zone.String(), Day: set.Day, Today: w.Today, Children: set.Children}
	w.In = in

	recs, err := household.People(s.app)
	if err != nil {
		return nil, fmt.Errorf("read people: %w", err)
	}
	w.Records = recs
	for _, r := range recs {
		w.Person[r.Id] = r
		in.People = append(in.People, model.Person{
			ID: r.Id, Name: r.GetString("name"), Short: shortName(r.GetString("name")), Role: r.GetString("role"),
			Group: r.GetString("schoolGroup"), Email: r.Email(),
		})
	}
	if in.Children == nil {
		in.Children = []string{}
	}

	fromT, toT := from.Day(), to.AddDays(1).Day()
	if set.TermCalendar != "" {
		in.TermCalendar = s.allDays(ctx, set.TermCalendar, fromT, toT, zone)
	}
	if err := s.loadPlaces(ctx, in, fromT, toT, zone); err != nil {
		return nil, err
	}
	if err := s.loadRows(in, from, to); err != nil {
		return nil, err
	}
	w.Contacts = s.contactPeople(ctx, referencedIDs(in, func(id string) bool { return w.Person[id] != nil }))
	for _, p := range sortedPeople(w.Contacts) {
		in.People = append(in.People, p)
	}
	if in.Homes, err = s.homes(ctx); err != nil {
		return nil, err
	}
	if viewer != nil {
		if err := s.withEvents(ctx, w, viewer, from, to); err != nil {
			return nil, err
		}
	}
	return w, nil
}

// maxEventDays is the longest window the calendar answers for; a longer one reads events for its first days only.
const maxEventDays = 60

// withEvents adds the adults' busy events of [from, to] at the viewer's level.
func (s *Service) withEvents(ctx context.Context, w *World, viewer *core.Record, from, to model.Date) error {
	if s.deps.Events == nil {
		return nil
	}
	if limit := from.AddDays(maxEventDays); to > limit {
		to = limit
	}
	events, err := s.deps.Events.Busy(ctx, viewer, from, to)
	if err != nil {
		return fmt.Errorf("read events: %w", err)
	}
	w.In.Events = events
	return nil
}

// allDays lists the closed days of a calendar that touch [from, to) as ranges: the days of its all-day events and the
// whole days, in the household's zone, that its timed events cover (as term time counts them, calendars.md); a
// built-in school holidays list gives its holidays.
func (s *Service) allDays(ctx context.Context, collection string, from, to time.Time, zone *time.Location) []model.Range {
	if holidays.IsBuiltin(collection) {
		return builtinDays(collection, from, to)
	}
	objs, err := s.store.Window(ctx, []string{collection}, from, to)
	if err != nil {
		return nil
	}
	var out []model.Range
	for _, o := range objs {
		root, err := contentline.Parse(o.Data)
		if err != nil {
			continue
		}
		insts, err := recur.Expand(root, recur.Options{From: from, To: to, Display: time.UTC})
		if err != nil {
			continue
		}
		for _, in := range insts {
			if in.Cancelled {
				continue
			}
			if !in.DateOnly {
				if r, ok := wholeDaysCovered(in.Start, in.End, zone); ok {
					r.Label = labelOf(in.Component)
					out = append(out, r)
				}
				continue
			}
			last := in.End.AddDate(0, 0, -1)
			if last.Before(in.Start) {
				last = in.Start
			}
			out = append(out, model.Range{From: model.DateOf(in.Start), To: model.DateOf(last), Label: labelOf(in.Component)})
		}
	}
	return out
}

func labelOf(c *contentline.Component) string {
	if c != nil {
		if l := c.Get("SUMMARY"); l != nil {
			return l.Text()
		}
	}
	return ""
}

// wholeDaysCovered is the run of whole days, in zone, that a timed event from start to end covers: from the first
// midnight at or after its start to the last midnight at or before its end. ok is false when it covers no whole day.
func wholeDaysCovered(start, end time.Time, zone *time.Location) (model.Range, bool) {
	st, en := start.In(zone), end.In(zone)
	first := time.Date(st.Year(), st.Month(), st.Day(), 0, 0, 0, 0, time.UTC)
	if st.After(time.Date(st.Year(), st.Month(), st.Day(), 0, 0, 0, 0, zone)) {
		first = first.AddDate(0, 0, 1)
	}
	endDay := time.Date(en.Year(), en.Month(), en.Day(), 0, 0, 0, 0, time.UTC)
	if !first.Before(endDay) {
		return model.Range{}, false
	}
	return model.Range{From: model.DateOf(first), To: model.DateOf(endDay.AddDate(0, 0, -1))}, true
}

// builtinDays are the holidays of a built-in school holidays list that touch [from, to), labelled with their names.
func builtinDays(id string, from, to time.Time) []model.Range {
	c, ok := holidays.School(id)
	if !ok {
		return nil
	}
	first, end := from.Format("2006-01-02"), to.Format("2006-01-02")
	var out []model.Range
	for _, p := range c.Periods() {
		if p.To >= first && p.From < end {
			out = append(out, model.Range{From: model.Date(p.From), To: model.Date(p.To), Label: p.Name})
		}
	}
	return out
}

func (s *Service) loadPlaces(ctx context.Context, in *engine.Inputs, from, to time.Time, zone *time.Location) error {
	var recs []*core.Record
	if err := s.app.RecordQuery(tPlaces).OrderBy("rowid ASC").All(&recs); err != nil {
		return fmt.Errorf("read places: %w", err)
	}
	for _, r := range recs {
		p := placeOf(r)
		if cal := r.GetString("closedCalendar"); cal != "" {
			p.Closed.Days = append(p.Closed.Days, s.allDays(ctx, cal, from, to, zone)...)
		}
		in.Places = append(in.Places, p)
	}
	return nil
}

// placeOf reads a place; its manual closed days are in Closed.Days, the calendar's are merged by the loader.
func placeOf(r *core.Record) model.Place {
	p := model.Place{
		ID: r.Id, Name: r.GetString("name"), Kind: r.GetString("kind"), Children: strList(r, "children"), Site: r.GetString("site"),
		CollectsFrom: r.GetString("collectsFrom"), Group: r.GetString("groupName"), Leader: r.GetString("leader"), Hours: []model.OpeningHours{},
		PickupNote: r.GetString("pickupNote"), Mail: r.GetString("mail"),
	}
	readJSON(r, "hours", &p.Hours)
	p.Closed = model.Closed{TermCalendar: r.GetBool("closedTerm"), Like: r.GetString("closedLike"), Days: []model.Range{}}
	readJSON(r, "closedDays", &p.Closed.Days)
	readJSON(r, "extraDays", &p.ExtraDays)
	return p
}

// The loader's WHERE clauses, shared with the query-plan test so that what the test explains is what runs.
const (
	whereRules     = "`start` <= {:to} AND (`end` = '' OR `end` >= {:from})"
	whereOverrides = "`date` >= {:from} AND `date` <= {:to}"
	whereClosures  = "`from` <= {:to} AND `to` >= {:from}"
	whereHandoffs  = "(`date` >= {:from} AND `date` <= {:to}) OR (`weekday` > 0 AND `start` <= {:to} AND (`end` = '' OR `end` >= {:from}))"
	whereMarks     = "`date` >= {:from} AND `date` <= {:to}"
	whereAway      = "`from` <= {:to} AND `to` >= {:from}"
	whereAsks      = "`state` = 'asked' OR (`state` IN ('yes', 'no') AND `date` >= {:from} AND `date` <= {:to})"
)

func (s *Service) loadRows(in *engine.Inputs, from, to model.Date) error {
	f, t := string(from), string(to)
	q := func(table, where string, p dbx.Params) ([]*core.Record, error) {
		var recs []*core.Record
		query := s.app.RecordQuery(table)
		if where != "" {
			query = query.AndWhere(dbx.NewExp(where, p))
		}
		if err := query.OrderBy("rowid ASC").All(&recs); err != nil {
			return nil, fmt.Errorf("read %s: %w", table, err)
		}
		return recs, nil
	}
	win := dbx.Params{"from": f, "to": t}
	recs, err := q(tRules, whereRules, win)
	if err != nil {
		return err
	}
	for _, r := range recs {
		in.Rules = append(in.Rules, ruleOf(r))
	}
	if recs, err = q(tOverrides, whereOverrides, win); err != nil {
		return err
	}
	for _, r := range recs {
		in.Overrides = append(in.Overrides, overrideOf(r))
	}
	if recs, err = q(tClosures, whereClosures, win); err != nil {
		return err
	}
	for _, r := range recs {
		in.Closures = append(in.Closures, closureOf(r))
	}
	if recs, err = q(tHandoffs, whereHandoffs, win); err != nil {
		return err
	}
	for _, r := range recs {
		in.Handoffs = append(in.Handoffs, handoffOf(r))
	}
	if recs, err = q(tMarks, whereMarks, win); err != nil {
		return err
	}
	for _, r := range recs {
		in.Marks = append(in.Marks, markOf(r))
	}
	if recs, err = q(tAway, whereAway, win); err != nil {
		return err
	}
	for _, r := range recs {
		in.HelperAway = append(in.HelperAway, awayOf(r))
	}
	if recs, err = q(tAsks, whereAsks, win); err != nil {
		return err
	}
	for _, r := range recs {
		a, _ := askOf(r)
		in.Asks = append(in.Asks, a)
	}
	return nil
}

func normUID(s string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "urn:uuid:")
}

// homes reads the Family book's homes: groups with their members, roles, e-mail addresses and Knows us via lines.
func (s *Service) homes(ctx context.Context) ([]model.Home, error) {
	book, err := s.store.CollectionBySlug(ctx, "", "addressbook", "family-book")
	if err != nil {
		return nil, nil // no Family book yet: no homes
	}
	objs, err := s.store.List(ctx, book.ID, true)
	if err != nil {
		return nil, fmt.Errorf("read the Family book: %w", err)
	}
	type entry struct {
		id   string
		card vcard.Card
	}
	byUID := map[string]entry{}
	var groups []entry
	for _, o := range objs {
		root, err := contentline.Parse(o.Data)
		if err != nil {
			continue
		}
		card, err := vcard.Read(root)
		if err != nil {
			continue
		}
		e := entry{o.ID, card}
		byUID[normUID(o.UID)] = e
		if card.Kind == "group" {
			groups = append(groups, e)
		}
	}
	var out []model.Home
	for _, g := range groups {
		h := model.Home{ID: g.id, Name: g.card.Name.Full, Members: []model.HomeMember{}, KnowsVia: []model.KnowsVia{}}
		for _, m := range g.card.Members {
			e, ok := byUID[normUID(m.Card)]
			if !ok {
				continue
			}
			name := e.card.Name.Full
			if name == "" {
				name = strings.TrimSpace(e.card.Name.Given + " " + e.card.Name.Family)
			}
			short := e.card.Name.Given
			if short == "" {
				short = shortName(name)
			}
			email := ""
			if len(e.card.Emails) > 0 {
				email = strings.ToLower(e.card.Emails[0].Value)
			}
			h.Members = append(h.Members, model.HomeMember{ID: e.id, Name: name, Short: short, Role: strings.ToUpper(m.Role), Email: email})
		}
		for _, k := range g.card.KnowsVia {
			h.KnowsVia = append(h.KnowsVia, model.KnowsVia{Person: k.Person, Text: k.How})
		}
		out = append(out, h)
	}
	return out, nil
}

// version hashes the inputs a viewer's answer depends on, plus a salt naming the answer.
func version(in *engine.Inputs, salt string) string {
	b, _ := json.Marshal(in) // Inputs holds plain data; encoding cannot fail
	sum := sha256.Sum256(append(b, salt...))
	return hex.EncodeToString(sum[:])[:24]
}

// LoadInputs builds the engine's inputs for [from, to] as the viewer sees them (nil: without the adults' events). It is
// what the Care calendar and the seed test read; handlers use it through load.
func (s *Service) LoadInputs(ctx context.Context, viewer *core.Record, from, to model.Date) (*engine.Inputs, error) {
	w, err := s.load(ctx, viewer, from, to)
	if err != nil {
		return nil, err
	}
	return w.In, nil
}

// sortedPeople lists contacts by id, so the engine's order never depends on a map.
func sortedPeople(m map[string]model.Person) []model.Person {
	out := make([]model.Person, 0, len(m))
	for _, p := range m {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
