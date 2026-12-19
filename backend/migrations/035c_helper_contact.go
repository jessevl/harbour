// @file 035c_helper_contact.go
// @description Migration 035c: the helper's contact link. `users.contactCard` is the UID of the helper's card in the Family book and `users.contactAddress` the address Harbour mails for notices; both are set in Settings. A helper with no sign-in that today has exactly one card of the same name with an address in the Family book gets that link, so notices keep reaching them. Anything less clear is left for an admin to set.
// Used by: the migration runner, internal/household (the person's fields) and internal/care (the address of a notice). Idempotent; there is no down migration.
package migrations

import (
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"

	"harbour/internal/calstore/vcard"
	"harbour/internal/contentline"
)

func init() {
	m.Register(RunHelperContact, nil)
}

// RunHelperContact applies migration 035c; it is idempotent (the test runs it twice).
func RunHelperContact(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users: %w", err)
	}
	changed := false
	for _, f := range []core.Field{
		&core.TextField{Name: "contactCard", Max: 255},
		&core.TextField{Name: "contactAddress", Max: 320},
	} {
		if users.Fields.GetByName(f.GetName()) == nil {
			users.Fields.Add(f)
			changed = true
		}
	}
	if changed {
		if err := app.Save(users); err != nil {
			return fmt.Errorf("add the helper contact fields: %w", err)
		}
	}
	return backfillHelperContacts(app)
}

type helperCardRow struct {
	UID  string `db:"uid"`
	Data string `db:"data"`
}

// backfillHelperContacts links the helpers that the name match found unambiguously. A helper who already has a link
// (or a sign-in address, which is used first) is left alone.
func backfillHelperContacts(app core.App) error {
	helpers, err := app.FindRecordsByFilter("users", "role = 'helper' && email = '' && contactCard = ''", "created", 0, 0)
	if err != nil || len(helpers) == 0 {
		return err
	}
	var rows []helperCardRow
	err = app.DB().NewQuery("SELECT o.uid AS uid, o.data AS data FROM dav_objects o JOIN dav_collections c ON c.id = o.collection " +
		"WHERE c.kind = 'addressbook' AND c.slug = 'family-book' AND c.owner = '' AND o.deletedAt = '' AND o.kind != 'group'").All(&rows)
	if err != nil {
		return fmt.Errorf("list the Family book: %w", err)
	}
	type found struct{ uid, address string }
	byName := map[string][]found{}
	for _, r := range rows {
		root, err := contentline.Parse([]byte(r.Data))
		if err != nil {
			continue
		}
		card, err := vcard.Read(root)
		if err != nil || len(card.Emails) == 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(card.Name.Full))
		byName[key] = append(byName[key], found{uid: r.UID, address: strings.ToLower(strings.TrimSpace(card.Emails[0].Value))})
	}
	for _, h := range helpers {
		matches := byName[strings.ToLower(strings.TrimSpace(h.GetString("name")))]
		if len(matches) != 1 {
			continue
		}
		h.Set("contactCard", matches[0].uid)
		h.Set("contactAddress", matches[0].address)
		if err := app.Save(h); err != nil {
			return fmt.Errorf("link %s to their card: %w", h.Id, err)
		}
	}
	return nil
}
