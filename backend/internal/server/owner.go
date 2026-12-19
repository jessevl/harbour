// @file owner.go
// @description What happens to accounts at start: HARBOUR_ADMIN_* creates the owner of an empty server, HARBOUR_RESET_ADMIN_* resets a password, and an owner without a superuser gets one.
// Used by: server.go (the OnServe hook, after the migrations).
//
// The contract is Yard's docs/api/suite.md. A PocketBase superuser is never made from the variables directly:
// the owner is, and the mirror in internal/household makes the superuser with the same e-mail address and password. The
// variables are one-shot by design: ADMIN_* does nothing once a person exists, and RESET_* logs a warning to remove it,
// because it would otherwise set the same password on every start. No log line holds a password or its length.
package server

import (
	"errors"
	"fmt"
	"log/slog"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/config"
	"harbour/internal/household"
)

// ensureOwner creates the household and its owner from HARBOUR_ADMIN_EMAIL and HARBOUR_ADMIN_PASSWORD when both are
// set, nobody exists yet and no setup token is set (with a token, Yard's claim makes the owner). Otherwise it logs why
// it did nothing. A bad password is logged and nothing is created.
func ensureOwner(app core.App, log *slog.Logger, cfg config.Config) error {
	if cfg.AdminEmail == "" && cfg.AdminPassword == "" {
		return nil
	}
	if cfg.AdminEmail == "" || cfg.AdminPassword == "" {
		log.Warn("HARBOUR_ADMIN_EMAIL and HARBOUR_ADMIN_PASSWORD must both be set; nothing created")
		return nil
	}
	if cfg.SetupToken != "" {
		log.Info("HARBOUR_ADMIN_EMAIL and HARBOUR_ADMIN_PASSWORD ignored: HARBOUR_SETUP_TOKEN is set, so Yard's claim makes the owner")
		return nil
	}
	n, err := household.CountPeople(app)
	if err != nil {
		return err
	}
	if n > 0 {
		log.Info("HARBOUR_ADMIN_EMAIL and HARBOUR_ADMIN_PASSWORD ignored: this server already has people; they only create the first account")
		return nil
	}
	if _, err := household.BootstrapOwner(app, cfg.AdminEmail, cfg.AdminPassword, cfg.TimeZone); err != nil {
		log.Error("HARBOUR_ADMIN_EMAIL and HARBOUR_ADMIN_PASSWORD did not create the owner; nothing created", "email", cfg.AdminEmail, "reason", err.Error())
		return nil
	}
	log.Info("Created the household owner and its superuser from HARBOUR_ADMIN_EMAIL", "email", cfg.AdminEmail)
	logHouseholdZone(app, log, cfg.TimeZone)
	return nil
}

// logHouseholdZone says which zone the household got, and warns when TZ was unset or not a zone name, so UTC was
// taken: all-day days, care, dinners and the term calendar follow that zone.
func logHouseholdZone(app core.App, log *slog.Logger, tz string) {
	h, err := household.Get(app)
	if err != nil {
		return
	}
	zone := h.GetString("timeZone")
	switch {
	case zone != "UTC" || tz == "UTC":
		log.Info("The household's time zone is "+zone, "timeZone", zone)
	case tz == "":
		log.Warn("TZ is not set, so the household's time zone is UTC. Days, care and dinners follow that zone; set TZ (such as TZ=Europe/Amsterdam) before the first start, or change the zone with PATCH /api/household.", "timeZone", zone)
	default:
		log.Warn(fmt.Sprintf("TZ %q is not a time zone name, so the household's time zone is UTC. Days, care and dinners follow that zone; use a name such as Europe/Amsterdam, or change the zone with PATCH /api/household.", tz), "timeZone", zone)
	}
}

// resetAdminPassword (managed by Yard: the database admin's password) sets the password of the person named by HARBOUR_RESET_ADMIN_EMAIL, or of the owner without it,
// to HARBOUR_RESET_ADMIN_PASSWORD. Nothing changes, with a log line saying why, for a password that breaks the rules or a
// person who does not exist.
func resetAdminPassword(app core.App, log *slog.Logger, cfg config.Config, managed bool) error {
	if cfg.ResetAdminPassword == "" {
		return nil
	}
	if err := household.CheckPassword(cfg.ResetAdminPassword); err != nil {
		log.Error("HARBOUR_RESET_ADMIN_PASSWORD is not a valid password; nothing changed", "reason", err.Error())
		return nil
	}
	if managed { // under Yard it is the database admin's password, nobody's app password
		email, err := household.SetDBAdmin(app, cfg.ResetAdminPassword)
		if errors.Is(err, household.ErrDBAdminPassword) {
			log.Error("HARBOUR_RESET_ADMIN_PASSWORD must be 8 characters to 71 bytes for the database admin; nothing changed")
			return nil
		} else if err != nil {
			return fmt.Errorf("reset database admin password: %w", err)
		}
		log.Warn(fmt.Sprintf("HARBOUR_RESET_ADMIN_PASSWORD set the password of the database admin %s; remove it from the environment now", email))
		return nil
	}
	var target *core.Record
	if cfg.ResetAdminEmail != "" {
		p, err := app.FindAuthRecordByEmail("users", cfg.ResetAdminEmail)
		if err != nil {
			log.Error("HARBOUR_RESET_ADMIN_PASSWORD changed nothing: nobody has the e-mail address of HARBOUR_RESET_ADMIN_EMAIL", "email", cfg.ResetAdminEmail)
			return nil
		}
		target = p
	} else {
		o, err := household.Owner(app)
		if err != nil {
			return err
		}
		if o == nil || o.Email() == "" {
			log.Error("HARBOUR_RESET_ADMIN_PASSWORD changed nothing: this server has no owner with an e-mail address yet")
			return nil
		}
		target = o
	}
	if err := household.ResetPassword(app, target, cfg.ResetAdminPassword); err != nil {
		return fmt.Errorf("reset password of %s: %w", target.Email(), err)
	}
	log.Warn(fmt.Sprintf("HARBOUR_RESET_ADMIN_PASSWORD set the password of %s; remove it from the environment now", target.Email()))
	return nil
}

// ensureOwnerSuperuser gives an owner who has no superuser one, for a server made before the contract; it never
// changes an existing one.
func ensureOwnerSuperuser(app core.App, log *slog.Logger) error {
	made, err := household.EnsureOwnerSuperuser(app)
	if err != nil {
		return fmt.Errorf("owner superuser: %w", err)
	}
	if made {
		log.Info("Created the superuser of the household owner, who signs in to /_/ with the same e-mail address and password")
	}
	return nil
}
