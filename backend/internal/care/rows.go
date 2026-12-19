// @file rows.go
// @description Rows to model and back: each care table's record read into the engine's types and written from them. JSON columns hold the same JSON the API carries.
// Used by: load.go and every handler that writes.
//
// All writes take a core.App so handlers can run them inside one transaction (docs/api/care.md: writes are atomic).
package care

import (
	"encoding/json"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/kinds"
	"harbour/internal/care/model"
)

// Table names.
const (
	tPlaces    = "places"
	tRules     = "care_rules"
	tOverrides = "care_overrides"
	tClosures  = "care_closures"
	tHandoffs  = "handoffs"
	tMarks     = "handoff_marks"
	tAway      = "helper_away"
	tAsks      = "care_asks"
	tLinks     = "care_ask_links"
)

// readJSON decodes a JSON column; an empty or null column leaves v alone.
func readJSON(rec *core.Record, key string, v any) {
	raw := strings.TrimSpace(rec.GetString(key))
	if raw == "" || raw == "null" {
		return
	}
	_ = json.Unmarshal([]byte(raw), v) // a column we wrote ourselves; unreadable text reads as empty
}

func strList(rec *core.Record, key string) []string {
	out := []string{}
	readJSON(rec, key, &out)
	return out
}

func newRecord(app core.App, table string) (*core.Record, error) {
	col, err := app.FindCachedCollectionByNameOrId(table)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", table, err)
	}
	return core.NewRecord(col), nil
}

func ruleOf(rec *core.Record) model.Rule {
	r := model.Rule{
		ID: rec.Id, Series: rec.GetString("series"), Child: rec.GetString("child"), Weekday: rec.GetInt("weekday"), Kind: rec.GetString("kind"),
		Place: rec.GetString("place"), People: strList(rec, "people"), Halves: strList(rec, "halves"), From: model.Time(rec.GetString("from")),
		To: model.Time(rec.GetString("to")), Follows: rec.GetBool("follows"), Weeks: rec.GetString("weeks"), Start: model.Date(rec.GetString("start")),
		End: model.Date(rec.GetString("end")), TermOnly: rec.GetBool("termOnly"), Draft: rec.GetBool("draft"),
	}
	if r.Weeks == "" {
		r.Weeks = "every"
	}
	readJSON(rec, "drop", &r.Drop)
	readJSON(rec, "pick", &r.Pick)
	if atOurHome(r.Kind) {
		r.Drop, r.Pick = nil, nil // care at home has no handoffs, whatever an older write stored
	}
	return r
}

func setRule(rec *core.Record, r model.Rule, createdBy string) {
	rec.Set("series", r.Series)
	rec.Set("child", r.Child)
	rec.Set("weekday", r.Weekday)
	rec.Set("kind", r.Kind)
	rec.Set("place", r.Place)
	rec.Set("people", nonNilStrings(r.People))
	rec.Set("halves", nonNilStrings(r.Halves))
	rec.Set("from", string(r.From))
	rec.Set("to", string(r.To))
	rec.Set("follows", r.Follows)
	rec.Set("weeks", r.Weeks)
	rec.Set("start", string(r.Start))
	rec.Set("end", string(r.End))
	rec.Set("termOnly", r.TermOnly)
	rec.Set("drop", r.Drop)
	rec.Set("pick", r.Pick)
	rec.Set("draft", r.Draft)
	if createdBy != "" {
		rec.Set("createdBy", createdBy)
	}
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func overrideOf(rec *core.Record) model.Override {
	o := model.Override{
		ID: rec.Id, Date: model.Date(rec.GetString("date")), Child: rec.GetString("child"), Reason: rec.GetString("reason"),
		Replaces: strList(rec, "replaces"), Pair: rec.GetString("pair"), State: rec.GetString("state"), Ask: rec.GetString("ask"),
	}
	readJSON(rec, "block", &o.Block)
	if o.Block != nil && atOurHome(o.Block.Kind) {
		o.Block.Drop, o.Block.Pick = nil, nil
	}
	return o
}

func setOverride(rec *core.Record, o model.Override, createdBy string) {
	rec.Set("date", string(o.Date))
	rec.Set("child", o.Child)
	rec.Set("reason", o.Reason)
	rec.Set("replaces", nonNilStrings(o.Replaces))
	rec.Set("block", o.Block)
	rec.Set("pair", o.Pair)
	rec.Set("state", o.State)
	rec.Set("ask", o.Ask)
	if createdBy != "" {
		rec.Set("createdBy", createdBy)
	}
}

func closureOf(rec *core.Record) model.Closure {
	c := model.Closure{
		ID: rec.Id, Place: rec.GetString("place"), From: model.Date(rec.GetString("from")), To: model.Date(rec.GetString("to")),
		AllGroups: rec.GetBool("allGroups"), Label: rec.GetString("label"),
	}
	readJSON(rec, "times", &c.Times)
	return c
}

func setClosure(rec *core.Record, c model.Closure) {
	rec.Set("place", c.Place)
	rec.Set("from", string(c.From))
	rec.Set("to", string(c.To))
	rec.Set("times", c.Times)
	rec.Set("allGroups", c.AllGroups)
	rec.Set("label", c.Label)
}

func handoffOf(rec *core.Record) model.StoredHandoff {
	return model.StoredHandoff{
		ID: rec.Id, Date: model.Date(rec.GetString("date")), Weekday: rec.GetInt("weekday"), Start: model.Date(rec.GetString("start")),
		End: model.Date(rec.GetString("end")), Time: model.Time(rec.GetString("time")), Kind: rec.GetString("kind"),
		Children: strList(rec, "children"), By: model.Who(rec.GetString("by")), Event: rec.GetString("event"),
	}
}

func setHandoff(rec *core.Record, h model.StoredHandoff, createdBy string) {
	rec.Set("date", string(h.Date))
	rec.Set("weekday", h.Weekday)
	rec.Set("start", string(h.Start))
	rec.Set("end", string(h.End))
	rec.Set("time", string(h.Time))
	rec.Set("kind", h.Kind)
	rec.Set("children", nonNilStrings(h.Children))
	rec.Set("by", string(h.By))
	rec.Set("event", h.Event)
	if createdBy != "" {
		rec.Set("createdBy", createdBy)
	}
}

// whoUnset is the `by` text of a mark that sets "Who?".
const whoUnset = "~"

// markOf reads a mark; its `by` column is empty (no change), "~" ("Who?") or a person's id.
func markOf(rec *core.Record) model.Mark {
	m := model.Mark{Leg: rec.GetString("leg"), State: rec.GetString("state"), At: model.Time(rec.GetString("at")), By: rec.GetString("doneBy"), Time: model.Time(rec.GetString("time"))}
	switch raw := rec.GetString("by"); raw {
	case "":
	case whoUnset:
		m.PersonSet = true
	default:
		m.PersonSet = true
		m.Person = raw
	}
	return m
}

func setMark(rec *core.Record, date model.Date, m model.Mark, ask string) {
	rec.Set("leg", m.Leg)
	rec.Set("date", string(date))
	switch {
	case !m.PersonSet:
		rec.Set("by", "")
	case m.Person == "":
		rec.Set("by", whoUnset)
	default:
		rec.Set("by", m.Person)
	}
	rec.Set("time", string(m.Time))
	rec.Set("state", m.State)
	rec.Set("at", string(m.At))
	rec.Set("doneBy", m.By)
	if ask != "" {
		rec.Set("ask", ask)
	}
}

func awayOf(rec *core.Record) model.Away {
	return model.Away{ID: rec.Id, Helpers: strList(rec, "helpers"), From: model.Date(rec.GetString("from")), To: model.Date(rec.GetString("to"))}
}

// askTarget is what an ask remembers about what it is for.
type askTarget struct {
	Legs  []string `json:"legs,omitempty"`
	Rules []string `json:"rules,omitempty"`
	Child string   `json:"child,omitempty"`
}

// askSent is one delivery of an ask.
type askSent struct {
	To  string `json:"to"`
	Via string `json:"via"`
	At  string `json:"at"`
}

func askOf(rec *core.Record) (model.Ask, askTarget) {
	a := model.Ask{
		ID: rec.Id, From: rec.GetString("from"), To: strList(rec, "to"), Kind: rec.GetString("kind"), Date: model.Date(rec.GetString("date")),
		Children: strList(rec, "children"), Text: rec.GetString("text"), State: rec.GetString("state"), AnsweredBy: rec.GetString("answeredBy"),
	}
	var t askTarget
	readJSON(rec, "target", &t)
	a.Child = t.Child
	readJSON(rec, "proposal", &a.Proposal)
	return a, t
}

// atOurHome is true for the kinds of care that happen in our own home (a parent at home, a helper who comes to us):
// the child does not move, so there is no drop-off or pick-up. A helper's own home keeps its handoffs.
func atOurHome(kind string) bool { return kind == kinds.KindHome || kind == kinds.KindHelperOurs }
