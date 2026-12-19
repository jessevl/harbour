// @file people.go
// @description People endpoints: add (admin) and change (admin, or a person's own name, initial, hue and quick actions; the quick actions are only ever the person's own, quickactions.go), with the rules that keep the household run: last-admin and owner protection, and what a role change may leave behind.
// Used by: routes.go. Removing a person is departures.go.
//
// An admin is always an adult, and at least one admin always exists: taking the flag from the last admin or changing
// their role is 409. The owner (owner.go) stays an adult admin. A person with mail accounts or connected accounts
// stays an adult: only adults have those, and nobody else could reach or remove them afterwards.
package household

import (
	"encoding/json"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

func conflict(msg string) error { return router.NewApiError(http.StatusConflict, msg, nil) }

func addPerson(opts Options) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error { return addPersonIn(e, opts) }
}

func addPersonIn(e *core.RequestEvent, opts Options) error {
	if _, err := RequireAdmin(e); err != nil {
		return err
	}
	var body struct {
		Name        string `json:"name"`
		Role        Role   `json:"role"`
		Hue         string `json:"hue"`
		Initial     string `json:"initial"`
		BirthDate   string `json:"birthDate"`
		SchoolGroup string `json:"schoolGroup"`
		Admin       bool   `json:"admin"`
	}
	if err := e.BindBody(&body); err != nil {
		return e.BadRequestError("Invalid request body.", err)
	}
	if opts.Managed && body.Role != RoleKid {
		return managedClosed("Adults are added in Yard.") // adults come from Yard; kids stay Harbour's own
	}
	rec, err := AddPerson(e.App, NewPerson{
		Name: body.Name, Role: body.Role, Hue: body.Hue, Initial: body.Initial, Admin: body.Admin,
		BirthDate: body.BirthDate, SchoolGroup: body.SchoolGroup,
	})
	if err != nil {
		return fail(e, err)
	}
	publish(e.App)
	return e.JSON(http.StatusOK, personView(rec, e.Auth))
}

// patchBody has a pointer per field so "not sent" differs from "set to empty".
type patchBody struct {
	Name        *string `json:"name"`
	Initial     *string `json:"initial"`
	Hue         *string `json:"hue"`
	Role        *Role   `json:"role"`
	BirthDate   *string `json:"birthDate"`
	SchoolGroup *string `json:"schoolGroup"`
	Admin       *bool   `json:"admin"`
	// QuickActions is raw so that JSON null (back to the defaults) differs from "not sent" (empty).
	QuickActions json.RawMessage `json:"quickActions"`
}

// onlyOwnFields is true when the body touches nothing but name, initial, hue and quick actions.
func (b patchBody) onlyOwnFields() bool {
	return b.Role == nil && b.BirthDate == nil && b.SchoolGroup == nil && b.Admin == nil
}

func patchPerson(opts Options) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error { return patchPersonIn(e, opts) }
}

func patchPersonIn(e *core.RequestEvent, opts Options) error {
	me, err := Require(e)
	if err != nil {
		return err
	}
	id := e.Request.PathValue("id")
	var body patchBody
	if err := e.BindBody(&body); err != nil {
		return e.BadRequestError("Invalid request body.", err)
	}
	if len(body.QuickActions) > 0 && id != me.ID {
		return router.NewForbiddenError("Quick actions are each person's own.", nil)
	}
	isAdmin := me.Role == RoleAdult && me.Admin
	if !isAdmin && (id != me.ID || !body.onlyOwnFields()) {
		return router.NewForbiddenError("Only an admin can change other people or these fields.", nil)
	}

	rec, err := recordByID(e.App, id)
	if err != nil {
		return err
	}
	if opts.Managed {
		// Yard owns who the adults are and what they may do; Harbour keeps their colour, initial and a kid's everything.
		isKid := Role(rec.GetString("role")) == RoleKid
		if (body.Role != nil && *body.Role != Role(rec.GetString("role"))) ||
			(!isKid && (body.Name != nil || body.Admin != nil)) {
			return managedClosed("An adult's name and role are managed in Yard.")
		}
	}
	if err := applyPatch(e.App, rec, body); err != nil {
		return fail(e, err)
	}
	publish(e.App)
	// Read the person back for the viewer so e-mail visibility follows the rule.
	return e.JSON(http.StatusOK, personView(rec, e.Auth))
}

// applyPatch validates the changes, protects the last admin and saves.
func applyPatch(app core.App, rec *core.Record, b patchBody) error {
	oldName := rec.GetString("name")
	wasDefaultInitial := rec.GetString("initial") == defaultInitial(oldName)
	role := Role(rec.GetString("role"))
	admin := rec.GetBool("admin")

	if b.Name != nil {
		name := strings.TrimSpace(*b.Name)
		if err := checkName(name); err != nil {
			return err
		}
		rec.Set("name", name)
		if b.Initial == nil && wasDefaultInitial {
			rec.Set("initial", defaultInitial(name))
		}
	}
	if b.Initial != nil {
		initial, err := cleanInitial(*b.Initial, rec.GetString("name"))
		if err != nil {
			return err
		}
		rec.Set("initial", initial)
	}
	if b.Hue != nil {
		if !contains(hueOrder, *b.Hue) {
			return fieldError("hue", "Unknown hue.")
		}
		rec.Set("hue", *b.Hue)
	}
	if len(b.QuickActions) > 0 {
		q, err := parseQuickActions(b.QuickActions)
		if err != nil {
			return err
		}
		if q == nil {
			rec.Set("quickActions", nil)
		} else {
			rec.Set("quickActions", q)
		}
	}
	if b.BirthDate != nil {
		if err := checkBirthDate(*b.BirthDate); err != nil {
			return err
		}
		rec.Set("birthDate", *b.BirthDate)
	}
	if b.SchoolGroup != nil {
		rec.Set("schoolGroup", strings.TrimSpace(*b.SchoolGroup))
	}
	if b.Role != nil {
		if !b.Role.valid() {
			return fieldError("role", "Role must be adult or kid.")
		}
		role = *b.Role
	}
	if b.Admin != nil {
		if *b.Admin && role != RoleAdult {
			return fieldError("role", "Only adults can be admins.")
		}
		admin = *b.Admin
	}
	if role != RoleAdult {
		admin = false // changing a role from adult drops admin
	}
	if role == RoleKid && rec.Email() != "" {
		return conflict(rec.GetString("name") + " signs in, so " + "stays an adult. A kid never signs in.")
	}
	if rec.GetBool("owner") && (role != RoleAdult || !admin) {
		return conflict(rec.GetString("name") + " owns this Harbour and stays an adult and an admin.")
	}
	if Role(rec.GetString("role")) == RoleAdult && role != RoleAdult {
		has, err := hasAdultAccounts(app, rec.Id)
		if err != nil {
			return err
		}
		if has {
			return conflict(rec.GetString("name") + " has mail accounts or connected accounts, which only adults have. They are removed in Settings first.")
		}
	}
	if rec.GetBool("admin") && !admin {
		n, err := adminCount(app)
		if err != nil {
			return err
		}
		if n <= 1 {
			return conflict("There must be at least one admin.")
		}
	}
	rec.Set("role", string(role))
	rec.Set("admin", admin)
	if err := app.Save(rec); err != nil {
		return saveError("save person", err)
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
