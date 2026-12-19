// @file create.go
// @description Create: what a finished sign-in sets up in one step: the connector row with sealed tokens, or, for the same provider account, the existing connector with new tokens (Reconnect). Used by every provider's connect flow.
// Used by: the providers' connect endpoints, tests.
//
// Reconnect is signing in again to the same account: the connector is reused, its tokens are replaced and its state
// goes back to `ok`; the mail accounts that follow it are told by mail's own sync (it finds the token works again).
package connectors

import (
	"context"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var zeroTime time.Time

// CreateSpec describes a connector to make.
type CreateSpec struct {
	User, Provider, Account, Label string
	Tokens                         Tokens
	Permissions                    Permissions
	CopyMode                       string // copy (default) or live
	NewEventsTo                    string // family (default) or account
	Schedule                       *Schedule
}

// Create makes a connector, or reconnects the one of the same provider account. The first check is queued.
func (r *Registry) Create(ctx context.Context, spec CreateSpec) (*core.Record, bool, error) {
	if _, ok := r.provider(spec.Provider); !ok {
		return nil, false, fmt.Errorf("no provider %q", spec.Provider)
	}
	if spec.Account == "" {
		return nil, false, &ValidationError{Field: "account", Message: "the provider did not name the account"}
	}
	col, err := r.app.FindCollectionByNameOrId("connectors")
	if err != nil {
		return nil, false, fmt.Errorf("find connectors: %w", err)
	}
	existing, err := r.app.FindFirstRecordByFilter("connectors", "user = {:u} && provider = {:p} && account = {:a}", map[string]any{"u": spec.User, "p": spec.Provider, "a": spec.Account})
	if err == nil {
		unlock := r.lock(existing.Id)
		defer unlock()
		if err := r.seal(existing, &spec.Tokens); err != nil {
			return nil, false, err
		}
		existing.Set("state", "ok")
		existing.Set("stateWords", "")
		existing.Set("failCount", 0)
		r.setTime(existing, "firstFailAt", zeroTime)
		if err := r.app.Save(existing); err != nil {
			return nil, false, fmt.Errorf("save connector: %w", err)
		}
		r.publish(existing, true)
		r.restartMail(existing.Id) // the mail account signs in again with the new tokens
		r.enqueueAt(ctx, existing.Id, r.Now(), true)
		return existing, true, nil
	}
	sched := Schedule{Every: "15m", During: "always"}
	if spec.Schedule != nil {
		if err := checkSchedule(*spec.Schedule); err != nil {
			return nil, false, err
		}
		sched = *spec.Schedule
	}
	rec := core.NewRecord(col)
	rec.Set("id", core.GenerateDefaultRandomId())
	rec.Set("user", spec.User)
	rec.Set("provider", spec.Provider)
	rec.Set("account", spec.Account)
	rec.Set("label", orDefault(spec.Label, spec.Account))
	rec.Set("state", "connecting")
	rec.Set("permissions", spec.Permissions)
	rec.Set("copyMode", orDefault(spec.CopyMode, "copy"))
	rec.Set("newEventsTo", orDefault(spec.NewEventsTo, "family"))
	rec.Set("schedule", sched)
	rec.Set("remotes", []Known{})
	rec.Set("scopes", []string{})
	rec.Set("failCount", 0)
	if err := r.seal(rec, &spec.Tokens); err != nil {
		return nil, false, err
	}
	if err := r.app.Save(rec); err != nil {
		return nil, false, fmt.Errorf("save connector: %w", err)
	}
	r.enqueueAt(ctx, rec.Id, r.Now(), true)
	return rec, false, nil
}
