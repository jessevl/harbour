// @file calendar.go
// @description Seeds the demo calendars: the seed's family week (9 to 15 November 2026) as ICS, the dinners, the school holidays term calendar, a work calendar and a visibility rule.
// Used by: seed.go (Ensure), the e2e suite, the range benchmark.
//
// The ICS files in testdata/calendar hold the events with {{jelle}}-style placeholders for the people, whose ids the
// server makes at random. The week answers /range with 23 events (15 in the main hours and 8 early-morning ones above its
// first hour) and 6 of 7 dinners planned (frontend/src/api/fixtures/h3Week.ts).
package seed

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/household"
	"harbour/internal/visibility"
)

//go:embed testdata/calendar/*.ics
var calendarFS embed.FS

//go:embed testdata/contacts/*.vcf
var contactsFS embed.FS

// people maps the placeholders of the testdata files to the ids of the fake household.
func people(app core.App) (map[string]string, error) {
	recs, err := household.People(app)
	if err != nil {
		return nil, err
	}
	byName := map[string]string{"Jelle": "jelle", "Mila": "mila", "Nina": "nina", "Tim": "tim", "Pip": "pip"}
	out := map[string]string{}
	for _, r := range recs {
		if key, ok := byName[r.GetString("name")]; ok {
			out["{{"+key+"}}"] = r.Id
		}
	}
	out["{{oma}}"], out["{{opa}}"] = CardRie, CardHans // contacts, not people of the household
	return out, nil
}

func fill(text string, ids map[string]string) string {
	for k, v := range ids {
		text = strings.ReplaceAll(text, k, v)
	}
	return text
}

// seedCalendars creates the family space, every person's collections and the seed week.
func seedCalendars(app core.App) error {
	ctx := context.Background()
	store := calstore.New(app)
	vis := visibility.New(app, store)
	calendar.New(app, store, vis) // plugs the term rewriter into this store

	if err := store.EnsureFamilySpace(ctx); err != nil {
		return err
	}
	recs, err := household.People(app)
	if err != nil {
		return err
	}
	for _, r := range recs {
		if err := store.EnsurePersonCollections(ctx, r); err != nil {
			return err
		}
	}
	ids, err := people(app)
	if err != nil {
		return err
	}

	// The term calendar first, so the football's closed days are written with it.
	term, err := store.CreateCollection(ctx, calstore.Collection{Kind: "calendar", Component: "VEVENT", Slug: "school-holidays", Name: "School holidays", Hue: "gray", Source: "local", Order: 4})
	if err != nil {
		return fmt.Errorf("create the school holidays calendar: %w", err)
	}
	if err := putICS(ctx, store, term.ID, "school-holidays.ics", ids); err != nil {
		return err
	}
	if err := setTermCalendar(app, term.ID); err != nil {
		return err
	}

	family, err := store.CollectionBySlug(ctx, "", "calendar", "family")
	if err != nil {
		return err
	}
	if err := putICS(ctx, store, family.ID, "family.ics", ids); err != nil {
		return err
	}
	for _, p := range []struct{ file, key string }{{"jelle.ics", "{{jelle}}"}, {"mila.ics", "{{mila}}"}} {
		c, err := store.CollectionBySlug(ctx, ids[p.key], "calendar", "personal")
		if err != nil {
			return err
		}
		if err := putICS(ctx, store, c.ID, p.file, ids); err != nil {
			return err
		}
	}
	// Jelle's Work calendar is a feed on the fake: seedConnectors (connectors.go) makes it with the same slug, `work`.

	if err := seedMeals(app, ids); err != nil {
		return err
	}
	// Jelle lets Mila see his personal calendar in full (the default is titles).
	personal, err := store.CollectionBySlug(ctx, ids["{{jelle}}"], "calendar", "personal")
	if err != nil {
		return err
	}
	everything := visibility.Everything
	return vis.SetRules(ctx, personal.ID, []visibility.RuleChange{{Viewer: "user:" + ids["{{mila}}"], Level: &everything}}, nil)
}

// putICS stores each UID of an ICS file as one object of the collection.
func putICS(ctx context.Context, store *calstore.Store, collection, file string, ids map[string]string) error {
	raw, err := calendarFS.ReadFile("testdata/calendar/" + file)
	if err != nil {
		return err
	}
	root, err := contentline.Parse(contentline.Normalize([]byte(fill(string(raw), ids))))
	if err != nil {
		return fmt.Errorf("parse %s: %w", file, err)
	}
	var order []string
	groups := map[string][]*contentline.Component{}
	for _, c := range root.Children {
		if c.Name != "VEVENT" {
			continue
		}
		uid := c.Get("UID").Value
		if _, ok := groups[uid]; !ok {
			order = append(order, uid)
		}
		groups[uid] = append(groups[uid], c)
	}
	for _, uid := range order {
		obj := contentline.NewComponent("VCALENDAR")
		obj.Add(contentline.NewLine("VERSION", "2.0"))
		obj.Add(contentline.NewLine("PRODID", calendar.ProdID))
		for _, c := range groups[uid] {
			obj.AddChild(c.Clone())
		}
		if _, err := store.Put(ctx, collection, strings.TrimSuffix(uid, "@harbour")+".ics", obj.Bytes(), calstore.PutOptions{Via: "api"}); err != nil {
			return fmt.Errorf("seed %s from %s: %w", uid, file, err)
		}
	}
	return nil
}

// setTermCalendar records the term calendar in the household's settings.
func setTermCalendar(app core.App, id string) error {
	h, err := household.Get(app)
	if err != nil {
		return err
	}
	settings := map[string]any{}
	if raw := h.GetString("settings"); raw != "" {
		_ = json.Unmarshal([]byte(raw), &settings)
	}
	if settings == nil {
		settings = map[string]any{}
	}
	settings["termCalendar"] = id
	h.Set("settings", settings)
	return app.Save(h)
}

// seedMeals writes the seed's dinners: six of seven days are planned.
func seedMeals(app core.App, ids map[string]string) error {
	col, err := app.FindCollectionByNameOrId("meals")
	if err != nil {
		return err
	}
	type meal struct {
		date, dish, cook, verb, reason string
		anyone, noCooking              bool
	}
	meals := []meal{
		{date: "2026-11-09", dish: "Pasta pesto", cook: "{{jelle}}", verb: "cooks"},
		{date: "2026-11-10", dish: "Pumpkin soup", cook: "{{mila}}", verb: "cooks"},
		{date: "2026-11-11", dish: "Leftovers", anyone: true},
		{date: "2026-11-12", dish: "Tacos", cook: "{{jelle}}", verb: "cooks"},
		{date: "2026-11-13", dish: "Pizza night", cook: "{{nina}}", verb: "picks"},
		{date: "2026-11-15", noCooking: true, reason: "At Oma’s"},
	}
	for _, m := range meals {
		r := core.NewRecord(col)
		r.Set("date", m.date)
		r.Set("dish", m.dish)
		r.Set("cook", ids[m.cook])
		r.Set("verb", m.verb)
		r.Set("anyone", m.anyone)
		r.Set("noCooking", m.noCooking)
		r.Set("reason", m.reason)
		if err := app.Save(r); err != nil {
			return fmt.Errorf("seed dinner %s: %w", m.date, err)
		}
	}
	return nil
}
