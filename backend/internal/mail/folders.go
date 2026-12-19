// @file folders.go
// @description upsertFolders: writes the folders a provider lists into `mail_folders` (path, name, role, UIDVALIDITY, UIDNEXT, HIGHESTMODSEQ, parent). A new Inbox, Sent, Archive, Spam or Trash is indexed (the sidebar's "All accounts" lists them); others are indexed when a person picks them or makes them in Harbour.
// Used by: accounts.go (a new account), the sync workers (every folder listing), routes_folders.go (a folder made or renamed).
package mail

import (
	"fmt"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mailsrc"
)

// indexedByDefault says which roles Harbour indexes without being asked.
func indexedByDefault(role string) bool {
	return role == mailsrc.RoleInbox || role == mailsrc.RoleSent || role == mailsrc.RoleArchive || role == mailsrc.RoleJunk || role == mailsrc.RoleTrash || role == mailsrc.RoleSnoozed
}

// upsertFolders makes the rows match the provider's listing: new folders are added, known ones updated (their
// `indexed` choice and sync state stay), and folders the provider no longer lists are removed.
func upsertFolders(app core.App, accountID string, fs []mailsrc.Folder) error {
	col, err := app.FindCollectionByNameOrId("mail_folders")
	if err != nil {
		return fmt.Errorf("find mail_folders: %w", err)
	}
	existing, err := app.FindRecordsByFilter("mail_folders", "account = {:a}", "", 0, 0, map[string]any{"a": accountID})
	if err != nil {
		return fmt.Errorf("list folders of %s: %w", accountID, err)
	}
	byPath := map[string]*core.Record{}
	for _, r := range existing {
		byPath[r.GetString("path")] = r
	}
	listed := map[string]bool{}
	for _, f := range fs {
		listed[f.Path] = true
		r := byPath[f.Path]
		if r == nil {
			r = core.NewRecord(col)
			r.Set("account", accountID)
			r.Set("path", f.Path)
			r.Set("indexed", indexedByDefault(roleOf(f)))
		}
		r.Set("name", f.Name)
		r.Set("role", roleOf(f))
		r.Set("providerId", f.ID)
		r.Set("uidNext", f.UIDNext)
		if r.IsNew() || r.GetInt("uidValidity") == 0 {
			r.Set("uidValidity", f.UIDValidity)
		}
		// highestModseq is where the worker's sync stands, not what the provider says now: overwriting it would make
		// the next sync skip the flag changes in between.
		if r.IsNew() {
			r.Set("highestModseq", "0")
		}
		if err := saveFolder(app, r, "name", "role", "providerId", "uidNext", "uidValidity"); err != nil {
			return fmt.Errorf("save folder %s: %w", f.Path, err)
		}
		byPath[f.Path] = r
	}
	for path, r := range byPath {
		if !listed[path] {
			if err := app.Delete(r); err != nil {
				return fmt.Errorf("remove folder %s: %w", path, err)
			}
			delete(byPath, path)
		}
	}
	return setParents(app, byPath)
}

// setParents points each folder at the listed folder whose path is its prefix up to a separator ("INBOX/School" under "INBOX").
func setParents(app core.App, byPath map[string]*core.Record) error {
	paths := make([]string, 0, len(byPath))
	for p := range byPath {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		parent := ""
		for i := len(p) - 1; i > 0; i-- {
			if (p[i] == '/' || p[i] == '.') && byPath[p[:i]] != nil {
				parent = byPath[p[:i]].Id
				break
			}
		}
		r := byPath[p]
		if r.GetString("parent") == parent {
			continue
		}
		r.Set("parent", parent)
		if err := saveFolder(app, r, "parent"); err != nil {
			return fmt.Errorf("set parent of %s: %w", p, err)
		}
	}
	return nil
}

// roleOf is a listed folder's role; a folder named "Snoozed" is the snooze folder when the provider gave it no role
// (IMAP has none for it, and Fastmail's JMAP role can be missing on an older mailbox).
func roleOf(f mailsrc.Folder) string {
	if f.Role == "" && strings.EqualFold(strings.TrimSpace(f.Name), "Snoozed") {
		return mailsrc.RoleSnoozed
	}
	return f.Role
}

// saveFolder writes a folder row. A new row is saved whole. A known row gets only the columns the listing owns: the
// row was read a moment ago, and saving all of it would write back a stale `indexed`, `lastUid` or `count` over a
// choice a person made, or a sync a worker finished, since then. The names are constants, never user input.
func saveFolder(app core.App, r *core.Record, columns ...string) error {
	if r.IsNew() {
		return app.Save(r)
	}
	set := make([]string, len(columns))
	params := dbx.Params{"id": r.Id}
	for i, c := range columns {
		set[i] = c + " = {:" + c + "}"
		params[c] = r.Get(c)
	}
	_, err := app.DB().NewQuery("UPDATE mail_folders SET " + strings.Join(set, ", ") + " WHERE id = {:id}").Bind(params).Execute()
	return err
}
