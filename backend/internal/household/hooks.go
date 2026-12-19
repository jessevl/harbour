// @file hooks.go
// @description Hooks that keep the household rules true whoever writes: no signups through the record API, and only one household row.
// Used by: internal/server (Setup).
//
// Registration is always closed. People come from the first run and from invitations, which save records on the
// server, not as requests, so they pass. The users collection also has no create rule (migration 001); the hook is the
// second lock. The one-row rule guards the household collection against a second row from any code path.
package household

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// RegisterHooks binds the household hooks to a standalone app.
func RegisterHooks(app core.App) { RegisterHooksFor(app, false) }

// RegisterHooksFor binds the household hooks to app. Managed by Yard the owner is not mirrored into the
// superusers: the superuser is its own account (yard.go).
func RegisterHooksFor(app core.App, managed bool) {
	registerOwnerHooks(app, managed)
	app.OnRecordCreateRequest("users").BindFunc(func(e *core.RecordRequestEvent) error {
		if e.HasSuperuserAuth() {
			return e.Next()
		}
		return e.ForbiddenError("Registration is closed. Ask an admin of this household for an invitation.", nil)
	})

	// A kid is a profile that never signs in: no e-mail address, however the record is written.
	app.OnRecordValidate("users").BindFunc(func(e *core.RecordEvent) error {
		if e.Record.GetString("role") == string(RoleKid) && e.Record.Email() != "" {
			return errors.New("household: a kid does not sign in")
		}
		return e.Next()
	})

	app.OnRecordCreate("household").BindFunc(func(e *core.RecordEvent) error {
		var n int
		if err := e.App.DB().NewQuery("SELECT COUNT(*) FROM household").Row(&n); err != nil {
			return err
		}
		if n > 0 {
			return errors.New("household: there is only one household per server")
		}
		return e.Next()
	})
}
