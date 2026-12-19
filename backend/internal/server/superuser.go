// @file superuser.go
// @description Points PocketBase at Harbour's public address, name and trusted proxy headers, warns when that address is missing or unfit, and replaces its installer so it never opens a browser. The superuser itself comes from the household owner (owner.go).
//
// Used by: internal/server.
package server

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	kitmw "github.com/jessevl/frameer/go/middleware"
	"github.com/jessevl/frameer/go/netaddr"

	"harbour/internal/config"
	"harbour/internal/household"
	"harbour/internal/suite"
)

// applyPublicURL points PocketBase's application URL at HARBOUR_PUBLIC_URL, which the account e-mail templates use for
// their links, and names the application Harbour instead of PocketBase's placeholder. It saves only on a change.
func applyPublicURL(app core.App, cfg config.Config) error {
	settings := app.Settings()
	changed := false
	if cfg.PublicURL != "" && settings.Meta.AppURL != cfg.PublicURL {
		settings.Meta.AppURL, changed = cfg.PublicURL, true
	}
	if len(cfg.TrustedProxyHeaders) > 0 && !slices.Equal(settings.TrustedProxy.Headers, cfg.TrustedProxyHeaders) {
		settings.TrustedProxy.Headers, changed = cfg.TrustedProxyHeaders, true
	}
	if settings.Meta.AppName == "Acme" {
		settings.Meta.AppName, changed = "Harbour", true
	}
	if !changed {
		return nil
	}
	return app.Save(settings)
}

// warnPublicURL logs one warning at start when the server address (HARBOUR_PUBLIC_URL, else the household's own) is
// unset, malformed or plain http to another machine. Admins see the same in the app (Settings, People and storage).
func warnPublicURL(app core.App, log *slog.Logger, cfg config.Config) {
	u := household.PublicURL(app, cfg.PublicURL)
	if problem := config.PublicURLProblem(u); problem != "" {
		log.Warn(problem)
	}
}

// printInstallerLink replaces PocketBase's default installer, which opens the installer page in a browser on
// every start until a superuser exists (every fresh dev or e2e data directory). It only prints the link, to stdout and not to the log.
func printInstallerLink(app core.App, systemSuperuser *core.Record, baseURL string) error {
	token, err := systemSuperuser.NewStaticAuthToken(30 * time.Minute)
	if err != nil {
		return fmt.Errorf("installer token: %w", err)
	}
	url := fmt.Sprintf("%s/_/#/pbinstall/%s", strings.TrimRight(baseURL, "/"), token)
	// To stdout only: the link holds a superuser token, and the logger would keep it in `_logs`.
	fmt.Println("No superuser yet (the household owner gets one when they have an e-mail address and a password): open the installer link, or run `/app/harbour superuser upsert EMAIL PASS` as user 10001:")
	fmt.Println(url)
	return nil
}

// bindSuperuserHomeOnly refuses every superuser sign-in (password, OTP, refresh, OAuth2) and superuser OTP request from
// a public address. Nothing in Harbour uses superuser auth over HTTP from outside: the browser signs in as a user, DAV,
// push and connectors have their own credentials, and jobs and backups use app methods. The request-wide half (tokens,
// /_/) is in securityMiddleware.
func bindSuperuserHomeOnly(app core.App, managed *suite.Managed) {
	app.OnRecordAuthRequest(core.CollectionNameSuperusers).BindFunc(func(e *core.RecordAuthRequestEvent) error {
		if managed.PublicHost(e.App, e.Request) {
			return e.NotFoundError("", nil)
		}
		if !netaddr.IsPrivate(e.RealIP()) {
			return e.ForbiddenError(kitmw.AdminHomeOnly, nil)
		}
		return e.Next()
	})
	app.OnRecordRequestOTPRequest(core.CollectionNameSuperusers).BindFunc(func(e *core.RecordCreateOTPRequestEvent) error {
		if managed.PublicHost(e.App, e.Request) {
			return e.NotFoundError("", nil)
		}
		if !netaddr.IsPrivate(e.RealIP()) {
			return e.ForbiddenError(kitmw.AdminHomeOnly, nil)
		}
		return e.Next()
	})
}
