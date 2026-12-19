// @file invitations.go
// @description Invitations: an admin makes a link for a person without a sign-in, the person opens it, sets an e-mail and a password, and is signed in.
// Used by: routes.go.
//
// The token is 32 random bytes, base64url, in the link only; the database holds its SHA-256. It lasts seven days, is
// good for one use, and a new invitation for the same person replaces the old one.
package household

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// InvitationLifetime is how long an invitation link works.
const InvitationLifetime = 7 * 24 * time.Hour

// HashToken is the SHA-256 of a token as the database stores it (hex).
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func invite(opts Options) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		me, err := RequireAdmin(e)
		if err != nil {
			return err
		}
		if opts.Managed {
			return managedClosed("Who signs in is managed in Yard.")
		}
		person, err := recordByID(e.App, e.Request.PathValue("id"))
		if err != nil {
			return err
		}
		if person.GetString("role") != string(RoleAdult) {
			return conflict(person.GetString("name") + " is a kid, and a kid does not sign in.")
		}
		if person.Email() != "" {
			return conflict("This person can already sign in.")
		}
		token, err := newToken()
		if err != nil {
			return fail(e, err)
		}
		expires := time.Now().Add(InvitationLifetime)
		err = e.App.RunInTransaction(func(tx core.App) error {
			old, err := tx.FindAllRecords("invitations", dbx.HashExp{"person": person.Id})
			if err != nil {
				return fmt.Errorf("find old invitations: %w", err)
			}
			for _, o := range old {
				if err := tx.Delete(o); err != nil {
					return fmt.Errorf("delete old invitation: %w", err)
				}
			}
			col, err := tx.FindCollectionByNameOrId("invitations")
			if err != nil {
				return fmt.Errorf("find invitations collection: %w", err)
			}
			inv := core.NewRecord(col)
			inv.Set("person", person.Id)
			inv.Set("tokenHash", HashToken(token))
			inv.Set("expiresAt", expires)
			inv.Set("invitedBy", me.ID)
			if err := tx.Save(inv); err != nil {
				return fmt.Errorf("save invitation: %w", err)
			}
			return nil
		})
		if err != nil {
			return fail(e, err)
		}
		return e.JSON(http.StatusOK, map[string]any{
			"url":       BaseURL(e, opts.PublicURL) + "/invite/" + token,
			"expiresAt": expires.UTC().Format(time.RFC3339),
		})
	}
}

// findInvitation returns the open invitation of a token: unused and not expired.
func findInvitation(app core.App, token string) (*core.Record, error) {
	inv, err := app.FindFirstRecordByFilter("invitations", "tokenHash = {:h} && usedAt = '' && expiresAt > {:now}",
		dbx.Params{"h": HashToken(token), "now": types.NowDateTime().String()})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, router.NewNotFoundError("This invitation is not valid any more.", nil)
	}
	if err != nil {
		return nil, fmt.Errorf("find invitation: %w", err)
	}
	return inv, nil
}

func showInvitation(e *core.RequestEvent) error {
	inv, err := findInvitation(e.App, e.Request.PathValue("token"))
	if err != nil {
		return fail(e, err)
	}
	person, err := recordByID(e.App, inv.GetString("person"))
	if err != nil {
		return fail(e, err)
	}
	h, err := Get(e.App)
	if err != nil {
		return fail(e, err)
	}
	inviter := ""
	if id := inv.GetString("invitedBy"); id != "" {
		if rec, err := e.App.FindRecordById("users", id); err == nil {
			inviter = rec.GetString("name")
		}
	}
	return e.JSON(http.StatusOK, map[string]any{
		"person":    map[string]string{"name": person.GetString("name"), "initial": person.GetString("initial"), "hue": person.GetString("hue")},
		"household": map[string]string{"name": h.GetString("name")},
		"invitedBy": map[string]string{"name": inviter},
	})
}

func acceptInvitation(opts Options) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		if opts.Managed {
			return e.NotFoundError("", nil) // invitations are off under Yard
		}
		return acceptInvitationOpen(e)
	}
}

func acceptInvitationOpen(e *core.RequestEvent) error {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := e.BindBody(&body); err != nil {
		return e.BadRequestError("Invalid request body.", err)
	}
	email := strings.TrimSpace(body.Email)
	if err := checkEmail(email); err != nil {
		return err
	}
	if err := checkPassword(body.Password); err != nil {
		return err
	}
	token := e.Request.PathValue("token")

	var personID string
	err := e.App.RunInTransaction(func(tx core.App) error {
		inv, err := findInvitation(tx, token)
		if err != nil {
			return err
		}
		person, err := recordByID(tx, inv.GetString("person"))
		if err != nil {
			return err
		}
		if other, err := findByEmail(tx, email); err != nil {
			return err
		} else if other != nil && other.Id != person.Id {
			return conflict("This e-mail address belongs to someone else.")
		}
		if person.GetString("role") != string(RoleAdult) {
			return conflict("A kid does not sign in.")
		}
		if person.Email() != "" {
			return conflict("This person can already sign in.")
		}
		person.SetEmail(email)
		person.SetPassword(body.Password)
		person.SetVerified(true)
		offerOnboarding(person)
		if err := tx.Save(person); err != nil {
			return saveError("save person", err)
		}
		inv.Set("usedAt", time.Now())
		if err := tx.Save(inv); err != nil {
			return fmt.Errorf("mark invitation used: %w", err)
		}
		personID = person.Id
		return nil
	})
	if err != nil {
		return fail(e, err)
	}
	person, err := recordByID(e.App, personID)
	if err != nil {
		return fail(e, err)
	}
	publish(e.App)
	return apis.RecordAuthResponse(e, person, "password", nil)
}
