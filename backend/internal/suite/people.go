// @file people.go
// @description The people Yard pushes, Harbour's binding of Frameer's Go kit `suite.People`: a person is an adult of the household, linked by `users.yardSub`; Yard's role maps to Harbour's flags (owner and admin are both admin, member is not); a linked non-owner is never promoted to owner; disabling ends sessions and device passwords and keeps the data; removal follows the household's own removal, with data=keep handing the person's own calendars and address books to the owner. Kids are profiles, not people: they never have a sub and are never listed, changed or removed by a push.
// Used by: routes.go (RegisterRoutes hands it to the kit's account routes).
package suite

import (
	"context"
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	kitsuite "github.com/jessevl/frameer/go/suite"

	"harbour/internal/household"
)

// people is Harbour's way of keeping the people Yard pushes. deps is the household's removal clean-up.
func people(deps *household.Departures) *kitsuite.People {
	return &kitsuite.People{
		Name: "Harbour", OwnerIsAdmin: true, RefuseOwnerPromotion: true,
		ListFilter: dbx.NewExp("role = 'adult'"),
		CheckAccount: func(u *core.Record) error {
			if household.Role(u.GetString("role")) != household.RoleAdult {
				return router.NewApiError(http.StatusConflict, "That account is not an adult of the household.", nil)
			}
			return nil
		},
		Create: func(tx core.App, sub string, in kitsuite.Input, pw string) (*core.Record, error) {
			return household.AddPerson(tx, household.NewPerson{
				Name: in.Name, Role: household.RoleAdult, Admin: in.Role != "member", Email: in.Email,
				Password: pw, YardSub: sub, Owner: in.Role == "owner", OfferOnboarding: true,
			})
		},
		// An initial that followed the old name follows the new one.
		BeforeUpdate: func(u *core.Record, in kitsuite.Input) {
			if u.GetString("initial") == household.DefaultInitial(u.GetString("name")) {
				u.Set("initial", household.DefaultInitial(in.Name))
			}
		},
		Changed: household.Changed,
		// The household's own removal: its clean-up steps run first. keep hands the person's own calendars and address
		// books to the owner, so before the owner exists it answers 409; delete removes them.
		Delete: func(ctx context.Context, app core.App, user *core.Record, keep bool) error {
			if keep {
				owner, err := household.Owner(app)
				if err != nil {
					return err
				}
				if owner == nil {
					return router.NewApiError(http.StatusConflict, "Harbour has no owner yet: finish its setup first.", nil)
				}
				ctx = household.WithKeep(ctx, owner.Id)
			}
			if err := deps.Run(ctx, user); err != nil {
				return err
			}
			if err := app.Delete(user); err != nil {
				return fmt.Errorf("delete person %s: %w", user.GetString("yardSub"), err)
			}
			return nil
		},
	}
}
