// @file routes.go
// @description Route registration for the server: /api/config, the household and job routes, and the SPA fallback.
//
// /api/health is answered by a middleware (kitmw.Health, bound in server.go). Used by: Setup in server.go.
package server

import (
	"context"
	"net"
	"net/http"
	"os"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/calstore/live"
	"harbour/internal/care"
	"harbour/internal/compass"
	"harbour/internal/config"
	"harbour/internal/contacts"
	"harbour/internal/dav"
	"harbour/internal/devices"
	"harbour/internal/family"
	"harbour/internal/household"
	"harbour/internal/jobs"
	"harbour/internal/mail"
	"harbour/internal/share"
	"harbour/internal/suite"
	"harbour/internal/visibility"
	"harbour/internal/zonechange"
)

// sharePerMinute is the rate limit of the public feed route: requests per address a minute.
const sharePerMinute = 60

// registerRoutes binds every route the server owns, in the pattern each package follows:
// the package exposes RegisterRoutes(r) and this function is the single place that calls them.
// The SPA fallback is last; Go's mux prefers the more specific API routes regardless, but keeping it last documents the intent.
func registerRoutes(r *router.Router[*core.RequestEvent], app core.App, cfg config.Config, managed *suite.Managed, version string, mailSvc *mail.Service, static func(*core.RequestEvent) error) error {
	r.GET("/api/config", configHandler(app, cfg, version))
	r.GET("/api/suite/apps", suiteAppsHandler(cfg))

	// The clean-up before a person is removed is filled once the services exist (departwire.go).
	departures := &household.Departures{}
	household.RegisterRoutes(r, household.Options{Managed: managed.On(), PublicURL: cfg.PublicURL, SetupToken: cfg.SetupToken, SetupSecret: cfg.SetupSecret, SetupSecretExpires: cfg.SetupSecretExpires, Departures: departures, ZoneChanged: zonechange.Start})
	suite.RegisterRoutes(r, managed, departures)
	jobs.RegisterRoutes(r)

	// The store, then visibility, then realtime; devices are shared with DAV.
	store := calstore.New(app)
	vis := visibility.New(app, store)
	notifier := live.New(app, store, vis)
	store.SetNotifier(notifier)
	dev := devices.New(app, devices.PublicURL(app, cfg.PublicURL))
	visibility.RegisterRoutes(r, vis)
	devices.RegisterRoutes(r, dev)

	// CalDAV and CardDAV over the same store, visibility and devices.
	davServer, err := dav.New(app, store, vis, dev, dav.ConfigFromEnv(os.Getenv))
	if err != nil {
		return err
	}
	dav.RegisterRoutes(r, app, davServer)

	// The calendar and contacts APIs and their jobs.
	cal := calendar.New(app, store, vis)
	davServer.SetClosedDay(cal.ClosedDay)
	calendar.RegisterRoutes(r, cal)
	con := contacts.New(app, store, vis, cal)
	contacts.RegisterRoutes(r, con)

	// Today, the Sunday review, dish suggestions and the family settings. family.SetMail and SetCare plug in here.
	fam := family.New(app, store, vis, cal)
	// Findings are compared with and accepted into the calendar, events say which mail they came from, and Today and the review show mail.
	mailSvc.SetCalendar(cal)
	mailSvc.SetPublicURL(devices.PublicURL(app, cfg.PublicURL))
	fam.SetMail(mailSvc.Facts())
	family.RegisterRoutes(r, fam)
	if m := jobs.Get(app); m != nil {
		calendar.RegisterJobs(app, m, cal, func(ctx context.Context) error {
			_, err := dev.PurgeRevoked(ctx, 30*24*time.Hour)
			return err
		})
		contacts.RegisterJobs(m, con)
	}

	// Mail accounts and address discovery. The sync supervisor, trays, reading and sending plug in here as their packages land.
	mail.RegisterRoutes(r, mailSvc)
	compass.RegisterRoutes(r, mailSvc.AI())
	if m := jobs.Get(app); m != nil {
		mail.RegisterJobs(m, mailSvc) // mail-rule-apply, mail-cache-empty and the cache sweep
	}

	// Care and push, the Care calendar and the closure action (carewire.go). Mail fills the drafts and the notice sender; until then prepared mails are mailto links.
	careSvc := care.New(app, store, vis, care.Deps{Events: care.CalendarEvents{Cal: cal}, PublicURL: devices.PublicURL(app, cfg.PublicURL), Now: func() time.Time { return calendar.Now() }})
	fam.SetCare(careSvc)
	cal.SetPlanResolver(care.PlanOf) // "From Nina's care plan" on the events the plan writes
	careSvc.SetDrafts(careDrafts{mailSvc})
	cal.SetInviter(mailSvc)
	care.RegisterRoutes(r, careSvc)
	care.RegisterJobs(app, careSvc)
	care.RegisterHooks(app, careSvc)
	wireCarePush(r, app, cfg, store, mailSvc, careSvc, cal)

	// Connectors, live-only calendars and the buoy's list of sources. Wrapped after mail: it plugs into the mail service and the store's notifier.
	reg := wireConnectors(r, app, cfg, store, vis, mailSvc, notifier, devices.PublicURL(app, cfg.PublicURL))
	wireDepartures(departures, app, store, mailSvc, reg)
	// A change of the household's zone rebuilds what followed the old one (zonechange).
	if m := jobs.Get(app); m != nil {
		zonechange.Register(m, zonechange.Deps{Store: store, Cal: cal, Care: careSvc})
	}

	// Published calendars (.ics feeds). The family home page (GET /api/home) is family's. Care's blocks plug in with SetCare.
	perAddress, err := persistentLimiter(app, "share", sharePerMinute, time.Minute)
	if err != nil {
		return err
	}
	shareSvc := share.New(app, store, vis, cal, share.Options{PublicURL: devices.PublicURL(app, cfg.PublicURL), PerAddress: perAddress})
	share.RegisterRoutes(r, shareSvc)

	r.GET("/{path...}", static)
	return nil
}

// configHandler returns the public settings the frontend needs before anyone signs in. publicUrl is the server address
// as set ("" when none is), so the app can tell an admin when the browser uses another one; contact is HARBOUR_CONTACT.
func configHandler(app core.App, cfg config.Config, version string) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		needsSetup, err := household.NeedsSetup(app)
		if err != nil {
			return e.InternalServerError("", err)
		}
		public := household.PublicURL(app, cfg.PublicURL)
		return e.JSON(http.StatusOK, map[string]any{
			"version":    version,
			"serverName": serverName(cfg, e.Request.Host),
			"needsSetup": needsSetup,
			"fake":       cfg.Fake,
			"davUrl":     davURL(public),
			"publicUrl":  public,
			"contact":    cfg.Contact,
		})
	}
}

// suiteAppsHandler answers the apps the app switcher lists (HARBOUR_SUITE_APPS), to signed-in people only. The list is
// empty, never null, when the variable is not set.
func suiteAppsHandler(cfg config.Config) func(*core.RequestEvent) error {
	apps := cfg.SuiteApps
	if apps == nil {
		apps = []config.SuiteApp{}
	}
	return func(e *core.RequestEvent) error {
		if _, err := household.Require(e); err != nil {
			return err
		}
		return e.JSON(http.StatusOK, map[string]any{"apps": apps})
	}
}

// davURL is the CalDAV/CardDAV base address for "Use Harbour in other apps", known before any device exists. It is ""
// when no server address is set (HARBOUR_PUBLIC_URL or the household's own): there is nothing to give a phone then.
func davURL(public string) string {
	if public == "" {
		return ""
	}
	return public + "/dav/"
}

// serverName is the configured HARBOUR_SERVER_NAME, or the host the browser used with its port removed.
func serverName(cfg config.Config, host string) string {
	if cfg.ServerName != "" {
		return cfg.ServerName
	}
	if name, _, err := net.SplitHostPort(host); err == nil {
		return name
	}
	return host
}
