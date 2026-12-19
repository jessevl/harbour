// @file departures.go
// @description DELETE /api/household/people/{id}: removing a person, with the rules that keep the household run (never yourself, never the owner, never the last admin) and the clean-up other packages plug in before the person's row goes.
// Used by: routes.go; internal/server adds the clean-up (its departures wiring).
//
// The person's row cascades to what hangs off it in the database (devices, push subscriptions, visibility rules, jobs,
// drafts and the outbox, a kid's care rules). What needs more than a row delete is done first by the Departures the
// server fills: connectors are disconnected (the grant ends at the provider where it can), mail accounts are removed
// with their workers and cache, and the person's own calendars and address books are deleted through calstore, so
// the search index and the contact keys follow. Care's own hook then makes their drop-offs and pick-ups from today
// on "Who?" (care/departures.go). Each step can be run again: a failure answers 500 or 409 and leaves the person in
// the household, so the admin tries again.
package household

import (
	"context"
	"fmt"
	"net/http"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Departures is the clean-up run before a person's row is deleted. The server adds a step per package that keeps
// something of a person outside the cascade of their row.
type Departures struct {
	mu    sync.Mutex
	steps []func(ctx context.Context, person *core.Record) error
}

// Add appends a step. A step answers an API error (*router.ApiError, such as 409) to stop the removal with that answer.
func (d *Departures) Add(step func(ctx context.Context, person *core.Record) error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.steps = append(d.steps, step)
}

// KeepKey carries, in the context of a removal, the id of the person who receives what the removed person made in their
// own space (the suite's data=keep). A step that deletes a person's own space hands it over instead when it is set.
type keepKey struct{}

// WithKeep marks ctx as a removal that keeps the person's own space for the person with this id.
func WithKeep(ctx context.Context, heir string) context.Context {
	return context.WithValue(ctx, keepKey{}, heir)
}

// KeepFor returns the heir set by WithKeep, or "" for a removal that deletes.
func KeepFor(ctx context.Context) string {
	heir, _ := ctx.Value(keepKey{}).(string)
	return heir
}

// Run runs the steps for person; the suite removal (internal/suite) calls it before deleting the row.
func (d *Departures) Run(ctx context.Context, person *core.Record) error { return d.run(ctx, person) }

func (d *Departures) run(ctx context.Context, person *core.Record) error {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	steps := append([]func(context.Context, *core.Record) error(nil), d.steps...)
	d.mu.Unlock()
	for _, step := range steps {
		if err := step(ctx, person); err != nil {
			return err
		}
	}
	return nil
}

// hasAdultAccounts reports whether a person has a mail account or a connector of their own.
func hasAdultAccounts(app core.App, id string) (bool, error) {
	for _, q := range []struct{ table, col string }{{"mail_accounts", "owner"}, {"connectors", "user"}} {
		if !app.HasTable(q.table) {
			continue
		}
		var n int
		err := app.DB().NewQuery(fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s = {:id}", q.table, q.col)).Bind(dbx.Params{"id": id}).Row(&n)
		if err != nil {
			return false, fmt.Errorf("count %s of %s: %w", q.table, id, err)
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

func deletePerson(opts Options) func(e *core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		me, err := RequireAdmin(e)
		if err != nil {
			return err
		}
		rec, err := recordByID(e.App, e.Request.PathValue("id"))
		if err != nil {
			return err
		}
		if opts.Managed && Role(rec.GetString("role")) != RoleKid {
			return managedClosed("Adults are removed in Yard.") // Yard removes adults
		}
		if rec.Id == me.ID {
			return conflict("You cannot remove yourself.")
		}
		if rec.GetBool("owner") {
			return conflict(rec.GetString("name") + " owns this Harbour and cannot be removed.")
		}
		if rec.GetBool("admin") {
			n, err := adminCount(e.App)
			if err != nil {
				return fail(e, err)
			}
			if n <= 1 {
				return conflict("There must be at least one admin.")
			}
		}
		if err := opts.Departures.run(e.Request.Context(), rec); err != nil {
			return fail(e, err)
		}
		if err := e.App.Delete(rec); err != nil {
			return e.InternalServerError("", err)
		}
		publish(e.App)
		return e.NoContent(http.StatusNoContent)
	}
}
