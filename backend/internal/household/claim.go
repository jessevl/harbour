// @file claim.go
// @description The setup claim of the Yard suite contract: POST /api/setup/claim makes the household and its first admin without a usable password and answers with a one-hour link, and GET/POST /api/claim/{token} let the person open it and choose a password.
// Used by: routes.go, setup.go.
//
// The contract is Yard's docs/api/suite.md. Without HARBOUR_SETUP_TOKEN nothing here exists: the claim answers 404 and
// the ordinary setup is as before. With it, the ordinary setup answers 401 unless it carries the token in
// X-Setup-Token, and the claim stays open until its admin has set a password through the link (the link's usedAt is the
// only state, so there is no flag to get out of step); while open, a repeated call with the same household and admin
// answers with a fresh link and deletes the earlier ones, a different body answers 409, and once spent every call is 409. The token is compared in constant time and after five wrong tries
// everything answers 429 for a minute. The link is 32 random bytes held only as their SHA-256, in the invitations
// collection, so it needs no migration; its person already has an e-mail address, so the ordinary invitation accept
// refuses it and only the claim accept signs the person in. Neither the token nor the link is ever logged.
package household

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	kitclaim "github.com/jessevl/frameer/go/claim"
)

// SetupTokenHeader carries the setup token.
const SetupTokenHeader = kitclaim.TokenHeader

// ClaimLifetime is how long the claim link works.
const ClaimLifetime = kitclaim.Lifetime

// setupSecretExpired is the 401 for the setup secret once it has expired.
const setupSecretExpired = "The setup secret has expired. Restart Harbour to get a new one."

// newTokenGuard checks HARBOUR_SETUP_TOKEN; nil without one.
func newTokenGuard(token string) *kitclaim.Guard {
	return kitclaim.NewGuard(token, kitclaim.GuardOptions{WrongText: kitclaim.WrongTokenText})
}

// newSecretGuard checks the setup secret printed at start, which works until expires; nil without one.
func newSecretGuard(secret string, expires time.Time) *kitclaim.Guard {
	return kitclaim.NewGuard(secret, kitclaim.GuardOptions{WrongText: kitclaim.WrongTokenText, Expires: expires, ExpiredText: setupSecretExpired})
}

func fieldError(field, msg string) error {
	return router.NewBadRequestError(msg, map[string]any{field: msg})
}

// validate checks the body against the contract's rules and returns the cleaned public URL.
func validateClaim(in *kitclaim.Input) (string, error) {
	in.Household.Name = strings.TrimSpace(in.Household.Name)
	in.Admin.Name = strings.TrimSpace(in.Admin.Name)
	in.Admin.Email = strings.TrimSpace(in.Admin.Email)
	if n := utf8.RuneCountInString(in.Household.Name); n < 1 || n > 80 {
		return "", fieldError("household.name", "1 to 80 characters.")
	}
	if checkTimeZone(in.Household.TimeZone) != nil {
		return "", fieldError("household.timeZone", "An IANA time zone such as Europe/Amsterdam.")
	}
	if n := utf8.RuneCountInString(in.Admin.Name); n < 1 || n > 80 {
		return "", fieldError("admin.name", "1 to 80 characters.")
	}
	if len(in.Admin.Email) > 254 || checkEmail(in.Admin.Email) != nil {
		return "", fieldError("admin.email", "A valid e-mail address of at most 254 characters.")
	}
	base := strings.TrimRight(strings.TrimSpace(in.PublicURL), "/")
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || len(base) > 300 {
		return "", fieldError("publicUrl", "An http or https address.")
	}
	return base, nil
}

// claimAdmin returns the admin a claim made and whether the claim is still open. The claim is open until its admin has
// set a password through the link, which marks the link used; a household made by the ordinary setup has no claim link
// at all and is not an open claim.
func claimAdmin(app core.App) (admin *core.Record, open bool, err error) {
	var people []*core.Record
	if err := app.RecordQuery("users").OrderBy("`users`.`rowid` ASC").Limit(1).All(&people); err != nil {
		return nil, false, fmt.Errorf("find claim admin: %w", err)
	}
	if len(people) == 0 {
		return nil, false, nil
	}
	invs, err := app.FindAllRecords("invitations", dbx.HashExp{"person": people[0].Id})
	if err != nil {
		return nil, false, fmt.Errorf("find claim links: %w", err)
	}
	if len(invs) == 0 {
		return nil, false, nil
	}
	for _, inv := range invs {
		if !inv.GetDateTime("usedAt").IsZero() {
			return nil, false, nil
		}
	}
	return people[0], true, nil
}

// refreshClaim checks a repeated body against the first one, then removes every earlier link of the open claim. The
// caller saves the fresh link in the same transaction.
func refreshClaim(tx core.App, in *kitclaim.Input, base string) (*core.Record, error) {
	admin, open, err := claimAdmin(tx)
	if err != nil {
		return nil, err
	}
	if !open {
		return nil, errAlreadySetUp()
	}
	h, err := Get(tx)
	if err != nil {
		return nil, err
	}
	if in.Household.Name != h.GetString("name") || in.Household.TimeZone != h.GetString("timeZone") ||
		in.Admin.Name != admin.GetString("name") || !strings.EqualFold(in.Admin.Email, admin.Email()) {
		return nil, router.NewApiError(http.StatusConflict, "This server is already being claimed with other details.", nil)
	}
	if h.GetString("publicUrl") != base {
		h.Set("publicUrl", base)
		if err := tx.Save(h); err != nil {
			return nil, saveError("save household address", err)
		}
	}
	old, err := tx.FindAllRecords("invitations", dbx.HashExp{"person": admin.Id})
	if err != nil {
		return nil, fmt.Errorf("find old claim links: %w", err)
	}
	for _, o := range old {
		if err := tx.Delete(o); err != nil {
			return nil, fmt.Errorf("remove old claim link: %w", err)
		}
	}
	return admin, nil
}

// claim is POST /api/setup/claim. The answers follow the contract: 404 without a token, 429, 401, 409, 503, 400, 200.
// The claim stays open until its admin has set a password through the link: while open, a repeated call with the same
// household and admin answers with a fresh link and the earlier ones stop working; a different body is a 409.
func claim(guard *kitclaim.Guard) *kitclaim.Flow {
	return &kitclaim.Flow{
		Guard: guard,
		Ready: func(app core.App) error {
			for _, name := range []string{"household", "users", "invitations"} {
				if _, err := app.FindCollectionByNameOrId(name); err != nil {
					return router.NewApiError(http.StatusServiceUnavailable, "Harbour is not ready yet.", nil)
				}
			}
			return nil
		},
		Spent: func(app core.App) (bool, error) {
			if need, err := NeedsSetup(app); err != nil || need {
				return false, err
			}
			_, open, err := claimAdmin(app)
			return !open, err
		},
		SpentError: errAlreadySetUp,
		Read: func(e *core.RequestEvent) (kitclaim.Input, string, error) {
			var in kitclaim.Input
			e.Request.Body = http.MaxBytesReader(e.Response, e.Request.Body, kitclaim.MaxBody)
			if err := json.NewDecoder(e.Request.Body).Decode(&in); err != nil {
				return in, "", router.NewBadRequestError("Send {household, admin, publicUrl} as JSON of at most 4 KiB.", nil)
			}
			base, err := validateClaim(&in)
			in.PublicURL = base // openClaim saves the cleaned address
			return in, base, err
		},
		PasswordBytes: 24,
		Open:          openClaim,
		After:         publish,
	}
}

// openClaim makes the household and its admin, or refreshes an open claim, and saves the link.
func openClaim(tx core.App, in kitclaim.Input, password, secret string, _, expires time.Time) error {
	col, err := tx.FindCollectionByNameOrId("invitations")
	if err != nil {
		return fmt.Errorf("find invitations collection: %w", err)
	}
	var admin *core.Record
	base := in.PublicURL
	if need, err := NeedsSetup(tx); err != nil {
		return err
	} else if need {
		h, err := CreateHousehold(tx, in.Household.Name, in.Household.TimeZone)
		if err != nil {
			return err
		}
		h.Set("publicUrl", base)
		if err := tx.Save(h); err != nil {
			return saveError("save household address", err)
		}
		admin, err = AddPerson(tx, NewPerson{Name: in.Admin.Name, Role: RoleAdult, Admin: true, Email: in.Admin.Email, Password: password})
		if err != nil {
			return err
		}
	} else if admin, err = refreshClaim(tx, &in, base); err != nil {
		return err
	}
	inv := core.NewRecord(col)
	inv.Set("person", admin.Id)
	inv.Set("tokenHash", HashToken(secret))
	inv.Set("expiresAt", expires)
	if err := tx.Save(inv); err != nil {
		return fmt.Errorf("save claim link: %w", err)
	}
	return nil
}

// requireSetupToken is the gate of the ordinary setup: with a token configured, a household still to be made needs it.
// Once the household exists the ordinary 409 applies.
func requireSetupToken(e *core.RequestEvent, guard *kitclaim.Guard) error {
	if guard == nil {
		return nil
	}
	if need, err := NeedsSetup(e.App); err != nil {
		return fail(e, err)
	} else if !need {
		return nil
	}
	return guard.Check(e)
}

// findClaim returns the open claim link of a token and the admin it belongs to.
func findClaim(app core.App, token string) (inv, person *core.Record, err error) {
	inv, err = findInvitation(app, token)
	if err != nil {
		return nil, nil, err
	}
	person, err = recordByID(app, inv.GetString("person"))
	if err != nil {
		return nil, nil, err
	}
	// Only the claim's person has an address already; an ordinary invitation is not a claim.
	if person.Email() == "" || !person.GetBool("admin") {
		return nil, nil, router.NewNotFoundError("This link is not valid any more.", nil)
	}
	return inv, person, nil
}

// showClaim is GET /api/claim/{token}. Under Yard ("managed": true) nobody signs in with a password, so the page asks for none.
func showClaim(opts Options) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error { return showClaimLink(e, opts.Managed) }
}

func showClaimLink(e *core.RequestEvent, managed bool) error {
	_, person, err := findClaim(e.App, e.Request.PathValue("token"))
	if err != nil {
		return fail(e, err)
	}
	h, err := Get(e.App)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{
		"person":    map[string]string{"name": person.GetString("name"), "email": person.Email()},
		"household": map[string]string{"name": h.GetString("name"), "timeZone": h.GetString("timeZone"), "publicUrl": h.GetString("publicUrl")},
		"managed":   managed,
	})
}

// acceptClaim is POST /api/claim/{token}/accept. Under Yard it sets no password: one sent in the body is ignored and the
// admin keeps the random, unusable one from the claim. Standalone the password is required.
func acceptClaim(opts Options) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error { return acceptClaimLink(e, opts.Managed) }
}

func acceptClaimLink(e *core.RequestEvent, managed bool) error {
	var body struct {
		Password string `json:"password"`
	}
	if err := e.BindBody(&body); err != nil {
		return e.BadRequestError("Invalid request body.", err)
	}
	if !managed {
		if err := checkPassword(body.Password); err != nil {
			return err
		}
	}
	token := e.Request.PathValue("token")
	var personID string
	err := e.App.RunInTransaction(func(tx core.App) error {
		inv, person, err := findClaim(tx, token)
		if err != nil {
			return err
		}
		if !managed {
			person.SetPassword(body.Password)
		}
		offerOnboarding(person)
		if err := tx.Save(person); err != nil {
			return saveError("save password", err)
		}
		inv.Set("usedAt", time.Now())
		if err := tx.Save(inv); err != nil {
			return fmt.Errorf("mark claim used: %w", err)
		}
		personID = person.Id
		return nil
	})
	if err != nil {
		var apiErr *router.ApiError
		if errors.As(err, &apiErr) {
			return apiErr
		}
		return e.InternalServerError("", err)
	}
	person, err := recordByID(e.App, personID)
	if err != nil {
		return fail(e, err)
	}
	return apis.RecordAuthResponse(e, person, "password", nil)
}
