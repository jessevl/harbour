// @file 016_family_space.go
// @description Migration 016: the family space (Family and Dinners and Birthdays calendars, the Family book and its folders) and every existing person's own calendar and, for adults, address book.
// Used by: the migration runner. Idempotent: each row is looked up by (owner, kind, slug) first; there is no down migration.
//
// calstore.EnsureFamilySpace and EnsurePersonCollections run the same steps for households created later; this file
// keeps its own copy because a merged migration must not change when the package it mirrors does.
package migrations

import (
	"database/sql"
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunFamilySpace, nil)
}

type folderSeed struct{ name, icon string }

var familyFolders = []folderSeed{{"Our household", "home"}, {"Relatives", "users"}, {"School and friends", "graduation-cap"}, {"Clubs", "trophy"}, {"Home services", "wrench"}}
var personalFolders = []folderSeed{{"Work", "briefcase"}, {"Everyone else", "users"}}

// RunFamilySpace applies migration 016; it is idempotent (the test runs it twice).
func RunFamilySpace(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("dav_collections"); err != nil {
		return fmt.Errorf("find dav_collections: %w", err)
	}
	type spec struct {
		kind, component, slug, name, hue, source, computed string
		order                                              int
	}
	family := []spec{
		{"calendar", "VEVENT", "family", "Family", "teal", "local", "", 1},
		{"calendar", "VEVENT", "meals", "Dinners", "orange", "computed", "meals", 2},
		{"calendar", "VEVENT", "birthdays", "Birthdays", "pink", "computed", "birthdays", 3},
		{"addressbook", "VCARD", "family-book", "Family book", "teal", "local", "", 1},
	}
	for _, s := range family {
		id, _, err := ensureCollection(app, "", s.kind, s.component, s.slug, s.name, s.hue, s.source, s.computed, s.order)
		if err != nil {
			return err
		}
		if s.slug == "family-book" {
			if err := ensureFolders(app, id, familyFolders); err != nil {
				return err
			}
		}
	}

	var people []struct {
		ID   string `db:"id"`
		Hue  string `db:"hue"`
		Role string `db:"role"`
	}
	if err := app.DB().NewQuery("SELECT id, hue, role FROM users").All(&people); err != nil {
		return fmt.Errorf("list people: %w", err)
	}
	for _, p := range people {
		if _, _, err := ensureCollection(app, p.ID, "calendar", "VEVENT", "personal", "Personal", p.Hue, "local", "", 10); err != nil {
			return err
		}
		if p.Role != "adult" {
			continue
		}
		id, _, err := ensureCollection(app, p.ID, "addressbook", "VCARD", "contacts", "Only mine", p.Hue, "local", "", 10)
		if err != nil {
			return err
		}
		if err := ensureFolders(app, id, personalFolders); err != nil {
			return err
		}
	}
	return nil
}

func ensureCollection(app core.App, owner, kind, component, slug, name, hue, source, computed string, order int) (id string, created bool, err error) {
	err = app.DB().NewQuery("SELECT id FROM dav_collections WHERE owner = {:o} AND kind = {:k} AND slug = {:s}").
		Bind(dbx.Params{"o": owner, "k": kind, "s": slug}).Row(&id)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, fmt.Errorf("find collection %s: %w", slug, err)
	}
	id = core.GenerateDefaultRandomId()
	now := types.NowDateTime().String()
	_, err = app.DB().NewQuery("INSERT INTO dav_collections (id, owner, kind, component, slug, name, hue, description, source, computed, work, leaveOut, `order`, modseq, purgedModseq, ruleEpoch, created, updated) " +
		"VALUES ({:id}, {:o}, {:k}, {:c}, {:s}, {:n}, {:h}, '', {:src}, {:comp}, 0, 0, {:ord}, 0, 0, 0, {:now}, {:now})").
		Bind(dbx.Params{"id": id, "o": owner, "k": kind, "c": component, "s": slug, "n": name, "h": hue, "src": source, "comp": computed, "ord": order, "now": now}).Execute()
	if err != nil {
		return "", false, fmt.Errorf("create collection %s: %w", slug, err)
	}
	return id, true, nil
}

func ensureFolders(app core.App, book string, folders []folderSeed) error {
	for i, f := range folders {
		var id string
		err := app.DB().NewQuery("SELECT id FROM contact_folders WHERE book = {:b} AND name = {:n}").Bind(dbx.Params{"b": book, "n": f.name}).Row(&id)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("find folder %s: %w", f.name, err)
		}
		now := types.NowDateTime().String()
		if _, err := app.DB().NewQuery("INSERT INTO contact_folders (id, book, name, icon, `order`, created, updated) VALUES ({:id}, {:b}, {:n}, {:i}, {:o}, {:now}, {:now})").
			Bind(dbx.Params{"id": core.GenerateDefaultRandomId(), "b": book, "n": f.name, "i": f.icon, "o": i + 1, "now": now}).Execute(); err != nil {
			return fmt.Errorf("create folder %s: %w", f.name, err)
		}
	}
	return nil
}
