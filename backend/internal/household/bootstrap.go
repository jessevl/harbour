// @file bootstrap.go
// @description BootstrapOwner and ResetPassword: what HARBOUR_ADMIN_* and HARBOUR_RESET_ADMIN_* do at start, kept here so they use the same rules as setup, invitations and the account route.
// Used by: internal/server (owner.go).
//
// BootstrapOwner is the first run without a browser: it makes the household and its first admin, who is the owner and
// so also the superuser (owner.go), on a database that has no people. ResetPassword sets a person's password and counts
// the setup claim that person may still hold as spent, so Yard's link cannot be used after the operator reset the
// password by hand. Neither logs a password; callers log what happened.
package household

import (
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// CheckPassword applies the length rules every way of setting a password shares.
func CheckPassword(password string) error { return checkPassword(password) }

// CountPeople returns how many people (rows of users) there are.
func CountPeople(app core.App) (int, error) {
	var n int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM users").Row(&n); err != nil {
		return 0, fmt.Errorf("count people: %w", err)
	}
	return n, nil
}

// BootstrapOwner creates the household (named "Home" unless one exists) and its first admin, an adult named after the
// part of the address before the @. It is one transaction and refuses a database that has people.
func BootstrapOwner(app core.App, email, password, timeZone string) (*core.Record, error) {
	email = strings.TrimSpace(email)
	if err := checkEmail(email); err != nil {
		return nil, err
	}
	if err := checkPassword(password); err != nil {
		return nil, err
	}
	if timeZone == "" || checkTimeZone(timeZone) != nil {
		timeZone = "UTC"
	}
	var owner *core.Record
	err := app.RunInTransaction(func(tx core.App) error {
		if n, err := CountPeople(tx); err != nil {
			return err
		} else if n > 0 {
			return errAlreadySetUp()
		}
		if need, err := NeedsSetup(tx); err != nil {
			return err
		} else if need {
			if _, err := CreateHousehold(tx, "Home", timeZone); err != nil {
				return err
			}
		}
		var err error
		owner, err = AddPerson(tx, NewPerson{Name: strings.SplitN(email, "@", 2)[0], Role: RoleAdult, Admin: true, Email: email, Password: password, OfferOnboarding: true})
		return err
	})
	if err != nil {
		return nil, err
	}
	return owner, nil
}

// ResetPassword sets the password of person, which ends their sessions and, for the owner, changes the superuser
// with it, and marks every unused invitation of theirs used: an open setup claim is spent.
func ResetPassword(app core.App, person *core.Record, password string) error {
	if err := checkPassword(password); err != nil {
		return err
	}
	return app.RunInTransaction(func(tx core.App) error {
		person.SetPassword(password)
		if err := tx.Save(person); err != nil {
			return saveError("save password", err)
		}
		invs, err := tx.FindAllRecords("invitations", dbx.And(dbx.HashExp{"person": person.Id}, dbx.NewExp("usedAt = '' OR usedAt IS NULL")))
		if err != nil {
			return fmt.Errorf("find invitations: %w", err)
		}
		for _, inv := range invs {
			inv.Set("usedAt", time.Now())
			if err := tx.Save(inv); err != nil {
				return fmt.Errorf("mark invitation used: %w", err)
			}
		}
		return nil
	})
}
