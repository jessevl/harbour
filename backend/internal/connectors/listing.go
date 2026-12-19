// @file listing.go
// @description The provider's list of calendars and address books: new ones are listed (and selected on the first listing), and one that leaves the list is marked gone and keeps its copy, never dropped by a listing.
// Used by: sync.go (syncLocked), view.go (gone collections), patch.go (removing a gone collection).
//
// A listing is not proof that a calendar was deleted: a provider can answer with a short page, leave out a calendar
// the person hid, or come back empty for a moment. Dropping a collection would delete its events with Harbour's own
// lines, its who-sees rules and any edit not yet pushed. So a connected collection the listing leaves out is marked
// `gone`: it is no longer synced, its copy stays, the history and the log say so, and the next listings look again (every
// check while one is gone). When the provider lists it again it syncs again; the person removes it in Settings ›
// Connectors (PATCH collections selected: false), which is the only way its copy is deleted.
package connectors

import (
	"context"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// anyGone reports whether a connected collection is missing from the provider's last listing.
func anyGone(known []Known) bool {
	for _, k := range known {
		if k.Gone {
			return true
		}
	}
	return false
}

// refreshCollections asks the provider for its calendars and books and returns the history line of what changed in the
// list. New ones are listed but not synced, except the first time, when the primary calendar and the default book are
// selected. A connected one that is missing is marked gone and keeps its copy.
func (r *Registry) refreshCollections(ctx context.Context, rec *core.Record, conn *Conn, p Provider) (string, error) {
	remotes, err := p.Collections(ctx, conn)
	if err != nil {
		return "", err
	}
	known := knownOf(rec)
	first := len(known) == 0
	byID := map[string]Known{}
	for _, k := range known {
		byID[k.ID] = k
	}
	perms := permissionsOf(rec)
	cur, err := r.collections(rec.Id)
	if err != nil {
		return "", err
	}
	have := map[string]collRow{}
	for _, c := range cur {
		if c.Remote != "" && !strings.HasPrefix(c.Remote, "moved:") {
			have[c.Remote] = c
		}
	}
	name := displayName(rec)
	var next []Known
	var notes []string
	seen := map[string]bool{}
	for _, rem := range remotes {
		if seen[rem.ID] {
			continue
		}
		seen[rem.ID] = true
		k, ok := byID[rem.ID]
		if !ok {
			k = Known{ID: rem.ID, Kind: rem.Kind, Hue: rem.Hue, Primary: rem.Primary, Selected: first && rem.Primary}
		}
		if k.Gone {
			k.Gone = false
			r.app.Logger().Info("connector: a collection is listed again", "connector", rec.Id, "remote", rem.ID)
			notes = append(notes, fmt.Sprintf("%s lists %q again; it syncs again", name, rem.Name))
		}
		k.Name, k.Primary = rem.Name, rem.Primary
		perm := perms.Calendar
		if k.Kind == "addressbook" {
			perm = perms.Contacts
		}
		if k.Selected && perm != "none" {
			if _, ok := have[k.ID]; !ok {
				if _, err := r.createCollection(ctx, rec, k); err != nil {
					return "", err
				}
			}
		}
		next = append(next, k)
	}
	missing := func(k Known) {
		if !k.Gone {
			r.app.Logger().Warn("connector: the provider no longer lists a connected collection; its copy is kept",
				"connector", rec.Id, "remote", k.ID, "listed", len(remotes))
			notes = append(notes, fmt.Sprintf("%s no longer lists %q; its copy stays in Harbour, no longer synced, until you remove it", name, k.Name))
		}
		k.Gone, k.Selected = true, true
		next = append(next, k)
		seen[k.ID] = true
	}
	for _, k := range known {
		if seen[k.ID] {
			continue
		}
		if _, ok := have[k.ID]; ok {
			missing(k)
		}
		// One that was only listed (not selected) has nothing in Harbour: it leaves the list.
	}
	for _, c := range cur {
		if _, ok := have[c.Remote]; ok && !seen[c.Remote] { // a collection of the connector the list never had
			missing(Known{ID: c.Remote, Kind: c.Kind, Name: c.Name, Hue: "gray"})
		}
	}
	rec.Set("remotes", next)
	if err := r.app.Save(rec); err != nil {
		return "", fmt.Errorf("save connector %s: %w", rec.Id, err)
	}
	return strings.Join(notes, "; "), nil
}
