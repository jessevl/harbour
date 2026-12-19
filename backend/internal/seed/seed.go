// @file seed.go
// @description With HARBOUR_FAKE=1, seeds the demo household once when the server starts: "The Verbeek home" with its five people.
// Used by: internal/server (Setup), the e2e suite through `make dev`.
//
// The seed is idempotent: it does nothing when a household exists, whether this seed or a real first run made it. Jelle,
// Mila and Nina can sign in with the fake password; the others have no sign-in, so invitations can be tried on them.
package seed

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/config"
	"harbour/internal/household"
)

// Domain is the e-mail domain of the fake sign-ins; it is reserved for tests (RFC 2606) and never delivers.
const Domain = "harbour.test"

// RegisterHooks seeds the fake household when the server starts, if cfg.Fake is set.
func RegisterHooks(app core.App, cfg config.Config) {
	if !cfg.Fake {
		return
	}
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		if err := Ensure(se.App, cfg.FakePassword); err != nil {
			return fmt.Errorf("seed fake household: %w", err)
		}
		return se.Next()
	})
}

// The Family-book cards of Oma Rie and Opa Hans: contacts who hold care, named in the plan by their card UIDs.
const (
	CardRie  = "5f0b6c1e-0000-4000-8000-00000000c007"
	CardHans = "5f0b6c1e-0000-4000-8000-00000000c006"
)

// fakePeople is the demo household, in the order they are added (and so listed).
var fakePeople = []struct {
	household.NewPerson
	login string // local part of the e-mail address; empty means no sign-in (always for a kid)
}{
	{household.NewPerson{Name: "Jelle", Role: household.RoleAdult, Admin: true, Hue: "blue"}, "jelle"},
	{household.NewPerson{Name: "Mila", Role: household.RoleAdult, Hue: "orange"}, "mila"},
	{household.NewPerson{Name: "Nina", Role: household.RoleKid, Hue: "teal", BirthDate: "2017-03-02", SchoolGroup: "group 5"}, ""},
	{household.NewPerson{Name: "Tim", Role: household.RoleKid, Hue: "purple", BirthDate: "2019-06-14", SchoolGroup: "group 3"}, ""},
	{household.NewPerson{Name: "Pip", Role: household.RoleKid, Hue: "pink", BirthDate: "2024-01-20"}, ""},
}

// Ensure creates the fake household unless a household already exists. password is the one of the fake sign-ins.
func Ensure(app core.App, password string) error {
	if password == "" {
		password = config.DefaultFakePassword
	}
	created := false
	err := app.RunInTransaction(func(tx core.App) error {
		need, err := household.NeedsSetup(tx)
		if err != nil {
			return err
		}
		if !need {
			return nil
		}
		if _, err := household.CreateHousehold(tx, "The Verbeek home", "Europe/Amsterdam"); err != nil {
			return err
		}
		for _, p := range fakePeople {
			in := p.NewPerson
			if p.login != "" {
				in.Email, in.Password = p.login+"@"+Domain, password
			}
			if _, err := household.AddPerson(tx, in); err != nil {
				return fmt.Errorf("add %s: %w", in.Name, err)
			}
		}
		created = true
		return nil
	})
	if err != nil || !created {
		return err
	}
	// The calendars and address books are written outside the transaction: calstore opens its own.
	if err := seedCalendars(app); err != nil {
		return fmt.Errorf("seed calendars: %w", err)
	}
	if err := seedContacts(app); err != nil {
		return fmt.Errorf("seed contacts: %w", err)
	}
	if err := seedConnectors(app); err != nil {
		return fmt.Errorf("seed connectors: %w", err)
	}
	if err := seedCare(app); err != nil {
		return fmt.Errorf("seed care: %w", err)
	}
	if err := seedEvening(app); err != nil {
		return fmt.Errorf("seed the Saturday evening: %w", err)
	}
	return nil
}
