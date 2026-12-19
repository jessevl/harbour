// @file 011_contact_folders.go
// @description Migration 011: `contact_folders`, the folders that sort an address book's cards (a column beside the card, never part of its text).
// Used by: the migration runner, internal/calstore, internal/contacts. Idempotent; there is no down migration.
//
// Folders are a column on `dav_objects` rather than address books or CATEGORIES because iOS and macOS show one book per
// account and iOS drops CATEGORIES when it edits a card.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunContactFolders, nil)
}

// RunContactFolders applies migration 011; it is idempotent (the test runs it twice).
func RunContactFolders(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("contact_folders"); err == nil {
		return nil
	}
	books, err := app.FindCollectionByNameOrId("dav_collections")
	if err != nil {
		return fmt.Errorf("find dav_collections: %w", err)
	}
	c := core.NewBaseCollection("contact_folders")
	c.Fields.Add(
		&core.RelationField{Name: "book", CollectionId: books.Id, Required: true, MaxSelect: 1, CascadeDelete: true},
		&core.TextField{Name: "name", Required: true, Min: 1, Max: 60},
		&core.TextField{Name: "icon", Max: 40},
		&core.NumberField{Name: "order", OnlyInt: true, Min: types.Pointer(0.0)},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	c.AddIndex("idx_contact_folders_book", false, "`book`, `order`", "")
	if err := app.Save(c); err != nil {
		return fmt.Errorf("create contact_folders: %w", err)
	}
	return nil
}
