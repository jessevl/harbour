// @file family.go
// @description EnsureFamilySpace and EnsurePersonCollections: the collections every household and every person has, created idempotently.
// Used by: internal/calendar (users hooks), cmd wiring; migrations 016, 019, 033 and 043h keep their own copies of the same steps.
package calstore

import (
	"context"
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type folderSeed struct{ name, icon string }

var familyFolders = []folderSeed{{"Our household", "home"}, {"Relatives", "users"}, {"School and friends", "graduation-cap"}, {"Clubs", "trophy"}, {"Home services", "wrench"}}
var personalFolders = []folderSeed{{"Work", "briefcase"}, {"Everyone else", "users"}}

// EnsureFamilySpace creates the family calendar, the computed Dinners, Birthdays, Care and Public holidays calendars, the Family book and its five folders, each only when missing.
func (s *Store) EnsureFamilySpace(ctx context.Context) error {
	specs := []Collection{
		{Kind: "calendar", Component: "VEVENT", Slug: "family", Name: "Family", Hue: "teal", Source: "local", Order: 1},
		{Kind: "calendar", Component: "VEVENT", Slug: "meals", Name: "Dinners", Hue: "orange", Source: "computed", Computed: "meals", Order: 2},
		{Kind: "calendar", Component: "VEVENT", Slug: "birthdays", Name: "Birthdays", Hue: "pink", Source: "computed", Computed: "birthdays", Order: 3},
		{Kind: "calendar", Component: "VEVENT", Slug: "care", Name: "Care", Hue: "yellow", Source: "computed", Computed: "care", Order: 4},
		{Kind: "calendar", Component: "VEVENT", Slug: "public-holidays", Name: "Public holidays", Hue: "green", Source: "computed", Computed: "holidays", Order: 5},
		{Kind: "addressbook", Component: "VCARD", Slug: "family-book", Name: "Family book", Hue: "teal", Source: "local", Order: 1},
	}
	for _, spec := range specs {
		c, err := s.ensure(ctx, spec)
		if err != nil {
			return err
		}
		if spec.Slug == "family-book" {
			if err := s.ensureFolders(c.ID, familyFolders); err != nil {
				return err
			}
		}
	}
	return nil
}

// EnsurePersonCollections creates a person's own calendar and, for adults, their address book with its two folders.
func (s *Store) EnsurePersonCollections(ctx context.Context, user *core.Record) error {
	id, hue := user.Id, user.GetString("hue")
	if _, err := s.ensure(ctx, Collection{Owner: id, Kind: "calendar", Component: "VEVENT", Slug: "personal", Name: "Personal", Hue: hue, Source: "local", Order: 10}); err != nil {
		return err
	}
	if user.GetString("role") != "adult" {
		return nil
	}
	book, err := s.ensure(ctx, Collection{Owner: id, Kind: "addressbook", Component: "VCARD", Slug: "contacts", Name: "Only mine", Hue: hue, Source: "local", Order: 10})
	if err != nil {
		return err
	}
	return s.ensureFolders(book.ID, personalFolders)
}

func (s *Store) ensure(ctx context.Context, spec Collection) (*Collection, error) {
	c, err := s.CollectionBySlug(ctx, spec.Owner, spec.Kind, spec.Slug)
	if err == nil {
		return c, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	c, err = s.CreateCollection(ctx, spec)
	if errors.Is(err, ErrExists) { // lost a race with another writer
		return s.CollectionBySlug(ctx, spec.Owner, spec.Kind, spec.Slug)
	}
	return c, err
}

func (s *Store) ensureFolders(book string, folders []folderSeed) error {
	for i, f := range folders {
		var n int
		if err := s.app.DB().NewQuery("SELECT COUNT(*) FROM contact_folders WHERE book = {:b} AND name = {:n}").Bind(dbx.Params{"b": book, "n": f.name}).Row(&n); err != nil {
			return fmt.Errorf("find folder %s: %w", f.name, err)
		}
		if n > 0 {
			continue
		}
		now := fmtTime(timeNow())
		_, err := s.app.DB().NewQuery("INSERT INTO contact_folders (id, book, name, icon, `order`, created, updated) VALUES ({:id}, {:b}, {:n}, {:i}, {:o}, {:now}, {:now})").
			Bind(dbx.Params{"id": core.GenerateDefaultRandomId(), "b": book, "n": f.name, "i": f.icon, "o": i + 1, "now": now}).Execute()
		if err != nil {
			return fmt.Errorf("create folder %s: %w", f.name, err)
		}
	}
	return nil
}
