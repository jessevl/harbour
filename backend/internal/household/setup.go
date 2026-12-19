// @file setup.go
// @description First run: GET /api/setup says whether a household exists, POST /api/setup creates it with its admin and people and signs the admin in.
// Used by: routes.go; internal/server (needsSetup in /api/config).
//
// Setup runs in one transaction, so a failure leaves nothing behind, and checks "no household yet" inside it, so two
// requests at once cannot both win (the second gets 409).
package household

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	validation "ganigeorgiev.com/pocketbase/ozzo-validation/v4"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	kitclaim "github.com/jessevl/frameer/go/claim"
)

// SetupInput is the body of POST /api/setup.
type SetupInput struct {
	Household struct {
		Name     string `json:"name"`
		TimeZone string `json:"timeZone"`
	} `json:"household"`
	Admin struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	} `json:"admin"`
	People []struct {
		Name        string `json:"name"`
		Role        Role   `json:"role"`
		BirthDate   string `json:"birthDate"`
		SchoolGroup string `json:"schoolGroup"`
	} `json:"people"`
}

func needsSetup(e *core.RequestEvent) error {
	need, err := NeedsSetup(e.App)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, map[string]bool{"needsSetup": need})
}

// errAlreadySetUp is the 409 of a second setup.
func errAlreadySetUp() error {
	return router.NewApiError(http.StatusConflict, "This server is already set up.", nil)
}

// Setup creates the household, its admin and the other people, all in one transaction. The people have no sign-in.
func Setup(app core.App, in SetupInput) (admin *core.Record, err error) {
	email := strings.TrimSpace(in.Admin.Email)
	if err := checkEmail(email); err != nil {
		return nil, within("admin.", err)
	}
	if err := checkPassword(in.Admin.Password); err != nil {
		return nil, within("admin.", err)
	}
	if in.Household.TimeZone == "" {
		in.Household.TimeZone = "UTC"
	}
	err = app.RunInTransaction(func(tx core.App) error {
		if need, err := NeedsSetup(tx); err != nil {
			return err
		} else if !need {
			return errAlreadySetUp()
		}
		if _, err := CreateHousehold(tx, in.Household.Name, in.Household.TimeZone); err != nil {
			return within("household.", err)
		}
		var err error
		admin, err = AddPerson(tx, NewPerson{
			Name: in.Admin.Name, Role: RoleAdult, Admin: true, Email: email, Password: in.Admin.Password, OfferOnboarding: true,
		})
		if err != nil {
			return within("admin.", err)
		}
		for i, p := range in.People {
			if _, err := AddPerson(tx, NewPerson{Name: p.Name, Role: p.Role, BirthDate: p.BirthDate, SchoolGroup: p.SchoolGroup}); err != nil {
				return within(fmt.Sprintf("people.%d.", i), err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return admin, nil
}

// within puts the part of the body a refused field belongs to before its name ("name" of the admin is "admin.name"), as the claim's checks name theirs; any other error is returned as it is.
func within(prefix string, err error) error {
	var apiErr *router.ApiError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusBadRequest {
		return err
	}
	switch fields := apiErr.RawData().(type) {
	case map[string]any:
		named := make(map[string]any, len(fields))
		for name, detail := range fields {
			named[prefix+name] = detail
		}
		return router.NewBadRequestError(apiErr.Message, named)
	case validation.Errors:
		named := make(validation.Errors, len(fields))
		for name, detail := range fields {
			named[prefix+name] = detail
		}
		return router.NewBadRequestError(apiErr.Message, named)
	}
	return err
}

func setup(guard *kitclaim.Guard) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error { return setupHandler(e, guard) }
}

func setupHandler(e *core.RequestEvent, guard *kitclaim.Guard) error {
	if err := requireSetupToken(e, guard); err != nil {
		return err
	}
	var in SetupInput
	if err := e.BindBody(&in); err != nil {
		return e.BadRequestError("Invalid request body.", err)
	}
	admin, err := Setup(e.App, in)
	if err != nil {
		var apiErr *router.ApiError
		if errors.As(err, &apiErr) {
			return apiErr
		}
		return e.InternalServerError("", err)
	}
	token, err := admin.NewAuthToken()
	if err != nil {
		return e.InternalServerError("Failed to create auth token.", err)
	}
	v, err := Load(e.App, admin)
	if err != nil {
		return fail(e, err)
	}
	admin.IgnoreEmailVisibility(true)
	return e.JSON(http.StatusOK, map[string]any{"token": token, "record": admin, "household": v})
}
