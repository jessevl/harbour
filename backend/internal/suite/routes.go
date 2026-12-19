// @file routes.go
// @description The suite account routes, from Frameer's Go kit `suite.RegisterAccountRoutes` bound to Harbour's people, roles and database admin: GET /api/suite/info (public) and POST /api/suite/signin (public, rate limited with password sign-in), and Yard's push routes (push key; Yard's proxy refuses them on public names) GET /api/suite/roles, GET /api/suite/people, PUT and DELETE /api/suite/people/{sub}, GET, PUT and DELETE /api/suite/dbadmin (the database admin), GET and PUT /api/suite/config (the gate's public names), guarded by `Authorization: Suite <push key>`. Standalone, all but info answer 404.
// Used by: internal/server (registerRoutes). Contract: docs/api/suite-accounts.md.
package suite

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	kitsuite "github.com/jessevl/frameer/go/suite"

	"harbour/internal/household"
)

// Roles are the descriptions Yard shows in its access matrix (80 characters at most each).
var Roles = map[string]string{
	"admin":  "Household, kids and the Home mailbox",
	"member": "Plans everything, reads their own mail",
}

// RegisterRoutes binds the account routes of the suite contract. m is nil when standalone, and then all but info answer
// as if absent. deps is the household's removal clean-up.
func RegisterRoutes(r *router.Router[*core.RequestEvent], m *Managed, deps *household.Departures) {
	kitsuite.RegisterAccountRoutes(r, m, kitsuite.AccountRoutes{People: people(deps), Roles: Roles, DBAdminEmail: household.DBAdminEmail})
}
