// @file owner.go
// @description The owner and the owner's superuser, the account contract of the Yard suite (Yard's docs/api/suite.md): the first admin is the owner, and a PocketBase superuser with the same e-mail address and the same password hash mirrors that one person, so the owner opens the database admin with the sign-in they already have.
// Used by: hooks.go (RegisterHooks), internal/server (the account at start and the password reset).
//
// The mirror runs in the execute hooks of `users`, after the owner's row is written, so every save of the owner is
// caught wherever it comes from (an invitation, a claim, the account route, the reset, a superuser editing the row) and
// it is part of the same transaction when there is one. Nothing else creates or changes that superuser. The hash is
// copied, not the password, so nothing here ever sees or stores a plain password. A change of password through
// the hash alone does not make PocketBase renew the superuser's token key, so the mirror does it, and the owner's
// password change ends the superuser's sessions as it ends the owner's. An owner without an e-mail address has no superuser.
package household

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Owner returns the household's owner, or nil when nobody is marked yet.
func Owner(app core.App) (*core.Record, error) {
	var owners []*core.Record
	if err := app.RecordQuery("users").AndWhere(dbx.NewExp("`users`.`owner` = 1")).Limit(1).All(&owners); err != nil {
		return nil, fmt.Errorf("find owner: %w", err)
	}
	if len(owners) == 0 {
		return nil, nil
	}
	return owners[0], nil
}

// registerOwnerHooks marks the first admin as owner and, standalone, mirrors the owner into the superusers.
func registerOwnerHooks(app core.App, managed bool) {
	app.OnRecordCreateExecute("users").BindFunc(func(e *core.RecordEvent) error {
		// A person Yard pushed is the owner only when Yard says so, never by being the first admin.
		if e.Record.GetBool("admin") && !e.Record.GetBool("owner") && e.Record.GetString("yardSub") == "" {
			if o, err := Owner(e.App); err != nil {
				return err
			} else if o == nil {
				e.Record.Set("owner", true)
			}
		}
		if err := e.Next(); err != nil {
			return err
		}
		if managed {
			return nil
		}
		return mirrorOwner(e.App, e.Record, "")
	})
	app.OnRecordUpdateExecute("users").BindFunc(func(e *core.RecordEvent) error {
		if err := e.Next(); err != nil {
			return err
		}
		if managed {
			return nil
		}
		return mirrorOwner(e.App, e.Record, e.Record.Original().Email())
	})
}

// mirrorOwner upserts the owner's superuser when person is the owner. The record is found by the owner's previous
// e-mail address (an e-mail change renames it) or the current one.
func mirrorOwner(app core.App, person *core.Record, previousEmail string) error {
	if !person.GetBool("owner") || person.Email() == "" {
		return nil
	}
	su, err := findOwnerSuperuser(app, person.Email(), previousEmail)
	if err != nil {
		return err
	}
	_, err = writeOwnerSuperuser(app, person, su)
	return err
}

func findOwnerSuperuser(app core.App, email, previousEmail string) (*core.Record, error) {
	if previousEmail != "" {
		if su, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, previousEmail); err == nil {
			return su, nil
		}
	}
	if su, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, email); err == nil {
		return su, nil
	}
	return nil, nil
}

// writeOwnerSuperuser creates su (nil) or brings it in step with the owner, saving only on a difference. It reports
// whether it saved.
func writeOwnerSuperuser(app core.App, owner, su *core.Record) (bool, error) {
	hash := owner.GetString("password:hash")
	if hash == "" {
		return false, nil
	}
	if su == nil {
		col, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
		if err != nil {
			return false, fmt.Errorf("find superusers collection: %w", err)
		}
		su = core.NewRecord(col)
	} else if su.Email() == owner.Email() && su.GetString("password:hash") == hash {
		return false, nil
	}
	hashChanged := su.GetString("password:hash") != hash
	su.SetEmail(owner.Email())
	su.SetRaw("password", &core.PasswordFieldValue{Hash: hash})
	if hashChanged && !su.IsNew() {
		su.RefreshTokenKey()
	}
	if err := app.Save(su); err != nil {
		return false, fmt.Errorf("mirror owner superuser %s: %w", owner.Email(), err)
	}
	return true, nil
}

// EnsureOwnerSuperuser creates the owner's superuser when there is none with the owner's address, for a household
// that was made before the owner existed. It never changes an existing superuser, so a password set with
// `superuser upsert` survives a restart. It reports whether it created one.
func EnsureOwnerSuperuser(app core.App) (bool, error) {
	owner, err := Owner(app)
	if err != nil || owner == nil || owner.Email() == "" {
		return false, err
	}
	if su, _ := findOwnerSuperuser(app, owner.Email(), ""); su != nil {
		return false, nil
	}
	return writeOwnerSuperuser(app, owner, nil)
}
