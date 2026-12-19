// @file 021_care_places.go
// @description Migration 021: the `places` collection (schools, pre-school groups, daycare and after-school care) and the helper every care migration uses to make a collection once.
// Used by: the migration runner, internal/care. Idempotent (an existing collection is kept); there is no down migration.
//
// The care tables have no API rules: care writes them with its own handlers (docs/api/care.md, "The rule"), so
// PocketBase's record API cannot write them either. Dates are text ("YYYY-MM-DD") and times are text ("HH:MM") so
// that they compare as strings in SQL. The self-references (`site`, `collectsFrom`, `closedLike`) are added after the
// first save, since a relation to the collection itself needs its id.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunCarePlaces, nil)
}

// careCollection makes the collection once: build adds its fields and indexes. It reports whether it made it.
func careCollection(app core.App, name string, build func(c *core.Collection) error) (*core.Collection, bool, error) {
	if c, err := app.FindCollectionByNameOrId(name); err == nil {
		return c, false, nil
	}
	c := core.NewBaseCollection(name)
	if err := build(c); err != nil {
		return nil, false, err
	}
	c.Fields.Add(
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	if err := app.Save(c); err != nil {
		return nil, false, fmt.Errorf("create %s: %w", name, err)
	}
	return c, true, nil
}

func careText(name string) *core.TextField { return &core.TextField{Name: name, Max: 2000} }
func careJSON(name string) *core.JSONField { return &core.JSONField{Name: name, MaxSize: 200_000} }

// RunCarePlaces applies migration 021; it is idempotent (the test runs it twice).
func RunCarePlaces(app core.App) error {
	dav, err := app.FindCollectionByNameOrId("dav_collections")
	if err != nil {
		return fmt.Errorf("find dav_collections: %w", err)
	}
	places, _, err := careCollection(app, "places", func(c *core.Collection) error {
		c.Fields.Add(
			&core.TextField{Name: "name", Required: true, Max: 200},
			&core.SelectField{Name: "kind", MaxSelect: 1, Required: true, Values: []string{"school", "pre", "day", "bso"}},
			careText("card"),
			careJSON("children"),
			careJSON("hours"),
			&core.RelationField{Name: "closedCalendar", CollectionId: dav.Id, MaxSelect: 1},
			&core.BoolField{Name: "closedTerm"},
			careJSON("closedDays"),
			careText("groupName"),
			careText("leader"),
			careText("pickupNote"),
			careText("mail"),
			careText("invoicesTo"),
			careJSON("extraDays"),
		)
		return nil
	})
	if err != nil {
		return err
	}
	changed := false
	for _, name := range []string{"closedLike", "site", "collectsFrom"} {
		if places.Fields.GetByName(name) == nil {
			places.Fields.Add(&core.RelationField{Name: name, CollectionId: places.Id, MaxSelect: 1})
			changed = true
		}
	}
	if changed {
		if err := app.Save(places); err != nil {
			return fmt.Errorf("add place references: %w", err)
		}
	}
	return nil
}
