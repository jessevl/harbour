// @file managed.go
// @description Managed mode in Harbour: Frameer's Go kit `suite` (managed mode, the push key, Yard's id token, sign-in, the hooks and the Yard gate) bound to Harbour's client id, name and HARBOUR_YARD_URL and HARBOUR_SUITE_SECRET. Harbour refuses a disabled account on every session (`RefuseDisabledOnEveryAuth`: OnRecordAuthRequest at priority -100, hook id `harbourSuiteDisabled`), not only on refresh.
// Used by: internal/server (routes, hooks, superuser refusal), routes.go. Contract: docs/api/suite-accounts.md.
package suite

import (
	"log/slog"

	kitsuite "github.com/jessevl/frameer/go/suite"

	"harbour/internal/config"
)

// ClientID is Harbour's id in Yard: the `aud` of its tokens and the `client_id` of its sign-in.
const ClientID = "harbour"

// Managed is the managed-mode state. A nil *Managed is a standalone Harbour.
type Managed = kitsuite.Managed

// New returns the managed state, or nil for a standalone Harbour. One variable alone, or a secret that is not 64 hex
// characters, is logged once (never the secret) and leaves Harbour standalone.
func New(cfg config.Config, log *slog.Logger) *Managed {
	return kitsuite.New(kitsuite.Options{ClientID: ClientID, Name: "Harbour", EnvPrefix: "HARBOUR", RefuseDisabledOnEveryAuth: true},
		cfg.YardURL, cfg.SuiteSecret, log)
}
