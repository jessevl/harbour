// @file require.go
// @description Require and RequireAdmin: the first line of every handler. They return the signed-in person or the API error to return as it is.
// Used by: every handler in the backend (AGENTS.md: "Every handler starts with household.Require and returns its error as is").
//
// The auth record is loaded from the database on each request, so a role or admin change takes effect at once.
// Routes that need no sign-in (health, config, setup, invitations, the sign-in endpoints) are the only exceptions and
// have a "public" row in the authorization matrix test.
package household

import (
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// Require returns the signed-in person. With roles, the person must have one of them. It answers 401 when nobody is
// signed in and 403 when the person (or a superuser, who is not a person) may not do this.
func Require(e *core.RequestEvent, roles ...Role) (*Person, error) {
	if e.Auth == nil {
		return nil, router.NewUnauthorizedError("Sign in to continue.", nil)
	}
	if e.Auth.Collection().Name != "users" {
		return nil, router.NewForbiddenError("Only people of the household can do this.", nil)
	}
	p := personView(e.Auth, e.Auth)
	if len(roles) > 0 && !slices.Contains(roles, p.Role) {
		return nil, router.NewForbiddenError("Your role may not do this.", nil)
	}
	return &p, nil
}

// RequireAdmin is Require for admins (adults with the admin flag).
func RequireAdmin(e *core.RequestEvent) (*Person, error) {
	p, err := Require(e, RoleAdult)
	if err != nil {
		return nil, err
	}
	if !p.Admin {
		return nil, router.NewForbiddenError("Only an admin can do this.", nil)
	}
	return p, nil
}
