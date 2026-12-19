// @file departwire.go
// @description The clean-up before a person is removed from the household (household.Departures): their connectors are disconnected, their mail accounts removed and their own calendars and address books deleted, each through the package that owns it.
// Used by: routes.go (registerRoutes).
//
// The person's row cascades to the rest (household/departures.go). These steps go first because a row delete would
// skip what the owning package does: the grant at the provider, the mail workers and cache on disk, the search index
// and contact keys of the store. Mail is checked before anything is removed, so a message being sent stops the
// removal with nothing changed.
package server

import (
	"context"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/connectors"
	"harbour/internal/household"
	"harbour/internal/mail"
)

// wireDepartures adds the clean-up steps to deps.
func wireDepartures(deps *household.Departures, app core.App, store *calstore.Store, mailSvc *mail.Service, reg *connectors.Registry) {
	deps.Add(func(ctx context.Context, person *core.Record) error {
		if err := mailSvc.DeleteAccountsOf(person.Id); err != nil {
			return err
		}
		var ids []string
		if err := app.DB().NewQuery("SELECT id FROM connectors WHERE user = {:u}").Bind(dbx.Params{"u": person.Id}).Column(&ids); err != nil {
			return fmt.Errorf("find connectors of %s: %w", person.Id, err)
		}
		for _, id := range ids {
			if _, err := reg.Disconnect(ctx, id, false); err != nil {
				return fmt.Errorf("disconnect %s: %w", id, err)
			}
		}
		owner := person.Id
		colls, err := store.Collections(ctx, calstore.CollectionFilter{Owner: &owner})
		if err != nil {
			return err
		}
		heir := household.KeepFor(ctx) // the suite's data=keep: their own space goes to the owner
		for _, c := range colls {
			if heir != "" && c.Source != "computed" && c.Source != "ics" && c.Connector == "" {
				if err := store.HandOver(ctx, c.ID, heir, person.GetString("name")); err != nil {
					return err
				}
				continue
			}
			if err := store.DeleteCollection(ctx, c.ID); err != nil {
				return err
			}
		}
		return nil
	})
}
