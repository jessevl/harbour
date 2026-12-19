// @file yard.go
// @description Harbour's database admin and managed start from Frameer's Go kit `accounts`: the PocketBase superuser under Yard is its own account, fixed at dbadmin@harbour.yard.local, that exists only while the owner has "Database admin" on in Yard (PUT /api/suite/dbadmin pushes a password; off removes it), and every managed start leaves it the only superuser and the users collection without OTP or OAuth2. Harbour's own owner hooks and mirror stay in owner.go and hooks.go.
// Used by: internal/suite (DBAdminEmail for the kit's dbadmin push routes), internal/server (ManagedStart in OnServe after the migrations; SetDBAdmin for HARBOUR_RESET_ADMIN_PASSWORD under Yard).
package household

import (
	"log/slog"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	kitaccounts "github.com/jessevl/frameer/go/accounts"
)

// DBAdminEmail is the superuser's fixed e-mail address under Yard.
const DBAdminEmail = "dbadmin@harbour.yard.local"

// ErrDBAdminPassword is a password that is too short or too long for PocketBase.
var ErrDBAdminPassword = kitaccounts.ErrDBAdminPassword

// SetDBAdmin creates the database admin, or sets its password (which ends its sessions), and returns its e-mail.
func SetDBAdmin(app core.App, password string) (string, error) {
	return kitaccounts.SetDBAdmin(app, DBAdminEmail, password)
}

// ManagedStart runs at every managed start, once, before the server answers: only the database admin stays a
// superuser (a mirror a standalone or older start left behind, and PocketBase's installer superuser, are deleted), and
// the users collection signs in with neither OTP nor OAuth2.
func ManagedStart(app core.App, log *slog.Logger) error {
	return kitaccounts.ManagedStart(app, DBAdminEmail, log)
}
