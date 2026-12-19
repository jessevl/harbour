// @file account.go
// @description POST /api/account/password: the signed-in person changes their own password and stays signed in on this device. POST /api/account/sign-out-everywhere: the person ends every session of theirs, this one too.
// Used by: routes.go; the frontend's Settings through authStore.
//
// The users collection has no update rule (only the household endpoints and the server write it), so PocketBase's own
// record update answers 403 for everybody. This route checks the old password,
// applies the same length rules as setup and invitations, and saves on the server. PocketBase renews the person's token
// key on a password change, which ends every other session; the answer carries a fresh token for this one. When the
// person is the owner, the superuser mirror follows in the same save (owner.go). A renewed token key also removes every
// push subscription of the person (push.RegisterHooks), for both routes: a browser that was signed in as them no longer
// is, so it must not go on getting their notices.
package household

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

func changePassword(opts Options) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		if _, err := Require(e); err != nil {
			return err
		}
		// Under Yard nobody has a password here, the owner included: it is changed in Yard.
		if opts.Managed {
			return managedClosed("Your password is changed in Yard.")
		}
		return changePasswordOpen(e)
	}
}

func changePasswordOpen(e *core.RequestEvent) error {
	var body struct {
		OldPassword string `json:"oldPassword"`
		Password    string `json:"password"`
	}
	if err := e.BindBody(&body); err != nil {
		return router.NewBadRequestError("Send {oldPassword, password}.", nil)
	}
	if !e.Auth.ValidatePassword(body.OldPassword) {
		return fieldError("oldPassword", "The current password is not right.")
	}
	if err := checkPassword(body.Password); err != nil {
		return err
	}
	person, err := recordByID(e.App, e.Auth.Id)
	if err != nil {
		return fail(e, err)
	}
	person.SetPassword(body.Password)
	if err := e.App.Save(person); err != nil {
		return fail(e, saveError("save password", err))
	}
	return apis.RecordAuthResponse(e, person, "password", nil)
}

// signOutEverywhere renews the person's token key, which makes every token PocketBase ever issued to them invalid:
// this device's, a shared computer's, a lost phone's. There is no fresh token in the answer, so this session ends too.
// Every row of the person in `sessions` goes with it (internal/sessions hooks the token key), so Settings › Security
// lists none. Device passwords for DAV are separate credentials and stay; they are revoked in Settings, Devices. The owner's
// superuser mirror (owner.go) shares the person's sign-in, so its sessions end with theirs.
func signOutEverywhere(e *core.RequestEvent) error {
	if _, err := Require(e); err != nil {
		return err
	}
	person, err := recordByID(e.App, e.Auth.Id)
	if err != nil {
		return fail(e, err)
	}
	person.RefreshTokenKey()
	if err := e.App.Save(person); err != nil {
		return fail(e, saveError("renew token key", err))
	}
	if person.GetBool("owner") && person.Email() != "" {
		if su, _ := findOwnerSuperuser(e.App, person.Email(), ""); su != nil {
			su.RefreshTokenKey()
			if err := e.App.Save(su); err != nil {
				return fail(e, saveError("renew superuser token key", err))
			}
		}
	}
	return e.NoContent(http.StatusNoContent)
}
