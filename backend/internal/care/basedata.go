// @file basedata.go
// @description WriteBase: the demo household's care as rows: four places, the 27 rules of the usual week, the sports-day override, the four stored handoffs, and both away rows. It is exactly the `base` of shared/care-vectors.json, with the people's ids filled in.
// Used by: internal/seed (the fake household), and the tests of this package.
//
// The seed test loads these rows back and checks that the engine's week of 9 November is the seed case of the vectors.
// Everything is written with the same row helpers the API uses, so nothing here can drift from the schema.
package care

import (
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/care/model"
	"harbour/internal/household"
)

// BaseIDs are the ids of the demo household's people.
type BaseIDs struct{ Jelle, Mila, Nina, Tim, Pip, Rie, Hans string }

// baseRule is one row of the table of the usual week.
type baseRule struct {
	child      string
	weekday    int
	kind       string
	place      string // a place key; for helpers and home, "" and people
	people     string // "helpers" or "jelle"
	halves     []string
	from, to   model.Time
	follows    bool
	end        model.Date
	termOnly   bool
	drop, pick *model.HandoffRef
}

func ref(t model.Time, by string) *model.HandoffRef {
	return &model.HandoffRef{Time: t, By: model.Who(by)}
}

// WriteBase writes the demo care. ids.* are user ids; the term calendar is the household's (already seeded).
func WriteBase(app core.App, ids BaseIDs) error {
	who := map[string]string{"jelle": ids.Jelle, "mila": ids.Mila, "rie": ids.Rie, "hans": ids.Hans, "nina": ids.Nina, "tim": ids.Tim, "pip": ids.Pip}
	r := func(key string) string { return who[key] }
	am, pm, both := []string{"am"}, []string{"pm"}, []string{"am", "pm"}
	const end, endPre = model.Date("2027-07-09"), model.Date("2026-12-18")

	return app.RunInTransaction(func(tx core.App) error {
		placeIDs := map[string]string{}
		type placeSpec struct {
			key, name, kind, group, leader, note, mail string
			children                                   []string
			hours                                      []model.OpeningHours
			term                                       bool
			days                                       []model.Range
			extra                                      *model.ExtraDays
			site, like, collects                       string
		}
		specs := []placeSpec{
			{key: "rozenhoek", name: "De Rozenhoek", kind: "school", note: "the side gate", mail: "administratie@rozenhoek.example", term: true, children: []string{ids.Nina, ids.Tim},
				hours: []model.OpeningHours{{Weekdays: []int{1, 2, 4, 5}, From: "08:30", To: "15:00"}, {Weekdays: []int{3}, From: "08:30", To: "12:30"}, {Weekdays: []int{5}, Group: "group 3", From: "08:30", To: "12:15"}}},
			{key: "preschool", name: "Pre-school group", kind: "pre", mail: "peuters@rozenhoek.example", children: []string{ids.Pip}, site: "rozenhoek", like: "rozenhoek",
				hours: []model.OpeningHours{{Weekdays: []int{2, 4}, From: "08:30", To: "12:00"}}},
			{key: "berkhof", name: "De Berkhof", kind: "day", group: "Egeltjes", leader: "Fenna", mail: "planning@berkhof.example", children: []string{ids.Pip},
				hours: []model.OpeningHours{{Weekdays: []int{1, 2, 3, 4, 5}, From: "08:00", To: "18:00"}},
				days:  []model.Range{{From: "2026-12-24", To: "2027-01-01", Label: "Christmas"}, {From: "2027-03-29", To: "2027-03-29", Label: "Easter Monday"}},
				extra: &model.ExtraDays{From: "08:00", To: "18:00", Price: "€84 a day"}},
			{key: "speelhoek", name: "Het Speelhoek", kind: "bso", mail: "planning@speelhoek.example", children: []string{ids.Nina, ids.Tim}, collects: "rozenhoek",
				hours: []model.OpeningHours{{Weekdays: []int{1, 2, 3, 4, 5}, From: "15:00", To: "18:00"}},
				days:  []model.Range{{From: "2026-12-24", To: "2027-01-01", Label: "Christmas"}},
				extra: &model.ExtraDays{From: "08:00", To: "18:00", Price: "€62.50 a day"}},
		}
		for _, p := range specs {
			rec, err := newRecord(tx, tPlaces)
			if err != nil {
				return err
			}
			v := PlaceJSON{
				Name: p.name, Kind: p.kind, Children: p.children, Hours: p.hours, Group: p.group, Leader: p.leader, PickupNote: p.note, Mail: p.mail,
				Closed: PlaceClosed{TermCalendar: p.term, Days: p.days}, ExtraDays: p.extra,
				Site: placeIDs[p.site], CollectsFrom: placeIDs[p.collects],
			}
			v.Closed.Like = placeIDs[p.like]
			setPlace(rec, v)
			if err := tx.Save(rec); err != nil {
				return fmt.Errorf("save place %s: %w", p.key, err)
			}
			placeIDs[p.key] = rec.Id
		}

		table := []baseRule{
			{"nina", 1, "school", "rozenhoek", "", am, "08:30", "15:00", false, end, true, ref("08:25", r("jelle")), nil},
			{"nina", 1, "bso", "speelhoek", "", pm, "15:00", "18:00", true, end, false, nil, ref("17:45", r("mila"))},
			{"nina", 2, "school", "rozenhoek", "", am, "08:30", "15:00", false, end, true, ref("08:25", r("mila")), ref("15:00", r("rie"))},
			{"nina", 2, "helper-ours", "", "helpers", pm, "15:00", "18:00", true, end, false, nil, nil},
			{"nina", 3, "school", "rozenhoek", "", am, "08:30", "12:30", false, end, true, ref("08:25", r("jelle")), ref("12:30", r("rie"))},
			{"nina", 3, "helper-theirs", "", "helpers", pm, "12:30", "18:00", true, end, false, nil, nil},
			{"nina", 4, "school", "rozenhoek", "", am, "08:30", "15:00", false, end, true, ref("08:25", r("mila")), nil},
			{"nina", 4, "bso", "speelhoek", "", pm, "15:00", "18:00", true, end, false, nil, ref("17:30", r("jelle"))},
			{"nina", 5, "school", "rozenhoek", "", am, "08:30", "15:00", false, end, true, ref("08:30", r("jelle")), ref("15:00", r("jelle"))},
			{"nina", 5, "home", "", "jelle", pm, "15:00", "18:00", true, end, false, nil, nil},
			{"tim", 1, "school", "rozenhoek", "", am, "08:30", "15:00", false, end, true, ref("08:25", r("jelle")), nil},
			{"tim", 1, "bso", "speelhoek", "", pm, "15:00", "18:00", true, end, false, nil, ref("17:45", r("mila"))},
			{"tim", 2, "school", "rozenhoek", "", am, "08:30", "15:00", false, end, true, ref("08:25", r("mila")), ref("15:00", r("rie"))},
			{"tim", 2, "helper-ours", "", "helpers", pm, "15:00", "18:00", true, end, false, nil, nil},
			{"tim", 3, "school", "rozenhoek", "", am, "08:30", "12:30", false, end, true, ref("08:25", r("jelle")), ref("12:30", r("rie"))},
			{"tim", 3, "helper-theirs", "", "helpers", pm, "12:30", "18:00", true, end, false, nil, nil},
			{"tim", 4, "school", "rozenhoek", "", am, "08:30", "15:00", false, end, true, ref("08:25", r("mila")), nil},
			{"tim", 4, "bso", "speelhoek", "", pm, "15:00", "18:00", true, end, false, nil, ref("17:30", r("jelle"))},
			{"tim", 5, "school", "rozenhoek", "", am, "08:30", "12:15", false, end, true, ref("08:30", r("jelle")), ref("12:15", r("jelle"))},
			{"tim", 5, "home", "", "jelle", pm, "12:15", "18:00", true, end, false, nil, nil},
			{"pip", 1, "day", "berkhof", "", both, "08:00", "18:00", false, end, false, ref("08:15", r("jelle")), ref("17:45", r("mila"))},
			{"pip", 2, "pre", "preschool", "", am, "08:30", "12:00", false, endPre, true, ref("08:25", r("mila")), ref("12:00", r("rie"))},
			{"pip", 2, "helper-ours", "", "helpers", pm, "12:00", "18:00", true, end, false, nil, nil},
			{"pip", 3, "day", "berkhof", "", both, "08:00", "18:00", false, end, false, ref("08:15", r("jelle")), ref("17:45", r("mila"))},
			{"pip", 4, "pre", "preschool", "", am, "08:30", "12:00", false, endPre, true, ref("08:25", r("mila")), ref("12:00", r("rie"))},
			{"pip", 4, "helper-theirs", "", "helpers", pm, "12:00", "18:00", true, end, false, nil, ref("17:30", r("jelle"))},
			{"pip", 5, "home", "", "jelle", both, "08:00", "18:00", false, end, false, nil, nil},
		}
		series := map[string]string{}
		ruleIDs := map[string]string{}
		for _, t := range table {
			rec, err := newRecord(tx, tRules)
			if err != nil {
				return err
			}
			key := fmt.Sprintf("%s-%d", t.child, t.weekday)
			if series[t.child] == "" {
				series[t.child] = core.GenerateDefaultRandomId()
			}
			rule := model.Rule{
				Series: series[t.child], Child: r(t.child), Weekday: t.weekday, Kind: t.kind, Place: placeIDs[t.place], Halves: t.halves,
				From: t.from, To: t.to, Follows: t.follows, Weeks: "every", Start: "2026-08-31", End: t.end, TermOnly: t.termOnly, Drop: t.drop, Pick: t.pick,
			}
			switch t.people {
			case "helpers":
				rule.People = []string{ids.Rie, ids.Hans}
			case "jelle":
				rule.People = []string{ids.Jelle}
			}
			setRule(rec, rule, ids.Jelle)
			if err := tx.Save(rec); err != nil {
				return fmt.Errorf("save rule %s: %w", key, err)
			}
			ruleIDs[key+"-"+t.kind] = rec.Id
		}

		sports, err := newRecord(tx, tOverrides)
		if err != nil {
			return err
		}
		setOverride(sports, model.Override{
			Date: "2026-11-13", Child: ids.Nina, Reason: model.ReasonEvent, Replaces: []string{ruleIDs["nina-5-school"]},
			Block: &model.BlockSpec{Kind: "school", Place: placeIDs["rozenhoek"], Halves: am, From: "08:30", To: "14:30", Label: "Sports day", Where: "Sports park West",
				Event: "h3-sports-day@harbour", Drop: ref("08:30", r("jelle")), Pick: ref("14:30", r("jelle"))},
		}, ids.Jelle)
		if err := tx.Save(sports); err != nil {
			return err
		}

		for _, h := range []model.StoredHandoff{
			{Date: "2026-11-09", Time: "16:15", Kind: "pick", Children: []string{ids.Nina}, By: model.Who(ids.Mila), Event: "h3-swim-mon@harbour"},
			{Date: "2026-11-10", Time: "16:00", Kind: "pick", Children: []string{ids.Tim}, By: model.Who(ids.Jelle), Event: "h3-dentist@harbour"},
			{Weekday: 3, Start: "2026-11-11", Time: "16:45", Kind: "pick", Children: []string{ids.Tim}, Event: "h3-football@harbour"},
			{Date: "2026-11-12", Time: "16:30", Kind: "pick", Children: []string{ids.Nina}, By: model.Who(ids.Jelle), Event: "h3-swim-thu@harbour"},
		} {
			rec, err := newRecord(tx, tHandoffs)
			if err != nil {
				return err
			}
			setHandoff(rec, h, ids.Jelle)
			if err := tx.Save(rec); err != nil {
				return err
			}
		}

		for _, a := range []model.Away{
			{Helpers: []string{ids.Rie, ids.Hans}, From: "2026-11-13", To: "2026-11-13"},
			{Helpers: []string{ids.Rie, ids.Hans}, From: "2026-11-23", To: "2026-12-06"},
		} {
			rec, err := newRecord(tx, tAway)
			if err != nil {
				return err
			}
			rec.Set("helpers", a.Helpers)
			rec.Set("from", string(a.From))
			rec.Set("to", string(a.To))
			rec.Set("createdBy", ids.Jelle)
			if err := tx.Save(rec); err != nil {
				return err
			}
		}
		return writeChildren(tx, []string{ids.Nina, ids.Tim, ids.Pip})
	})
}

// writeChildren stores the children who need care in the household's settings.
func writeChildren(app core.App, kids []string) error {
	h, err := household.Get(app)
	if err != nil {
		return err
	}
	all := map[string]any{}
	if text := h.GetString("settings"); text != "" {
		_ = json.Unmarshal([]byte(text), &all)
	}
	if all == nil {
		all = map[string]any{}
	}
	all["care"] = map[string]any{"day": defaultDay, "children": kids}
	h.Set("settings", all)
	return app.Save(h)
}
