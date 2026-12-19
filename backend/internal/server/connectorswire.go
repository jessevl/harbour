// @file connectorswire.go
// @description Wires the connectors: the registry over the store and visibility, the ICS feed provider, live-only mode as the computed and remote plug-in of kind "connector", the notifier that queues a push after a person's write, the token source for XOAUTH2 mail, the routes, the jobs, and with HARBOUR_FAKE=1 the in-process fakes and their controls.
// Used by: routes.go (registerRoutes).
package server

import (
	"context"
	"log"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/calstore"
	"harbour/internal/config"
	"harbour/internal/connectors"
	"harbour/internal/connectors/fakes"
	"harbour/internal/connectors/google"
	"harbour/internal/connectors/icloud"
	"harbour/internal/connectors/icsfeed"
	"harbour/internal/connectors/mailbridge"
	"harbour/internal/connectors/msgraph"
	"harbour/internal/discover"
	"harbour/internal/jobs"
	"harbour/internal/mail"
	"harbour/internal/netguard"
	"harbour/internal/seed"
	"harbour/internal/visibility"
)

// wireConnectors registers the connectors. The providers (msgraph, google, icloud) register here too.
func wireConnectors(r *router.Router[*core.RequestEvent], app core.App, cfg config.Config, store *calstore.Store, vis *visibility.Service,
	mailSvc *mail.Service, notifier calstore.Notifier, publicURL func() string) *connectors.Registry {
	opts := connectors.Options{}
	if cfg.Fake {
		opts.Transport = fakes.Default().Transport()
	}
	reg := connectors.New(app, store, vis, opts)
	reg.Register(icsfeed.New())
	ms := msgraph.New(app, reg, msgraph.Options{})
	reg.Register(ms)
	googleOpts := google.Options{}
	if cfg.Fake {
		googleOpts.AuthorizeURL, googleOpts.RequestOrigin = "/api/fake/google/authorize", true // the browser cannot reach accounts.google.com there
	}
	gp := google.New(app, reg, googleOpts)
	reg.Register(gp)
	reg.Register(icloud.New("icloud"))
	reg.Register(icloud.New("caldav"))
	store.RegisterComputed(calstore.RemoteKind, reg.Live())
	store.RegisterRemote(calstore.RemoteKind, reg.Live())
	store.SetNotifier(reg.WrapNotifier(notifier))
	mailSvc.SetTokenSource(reg)
	reg.SetMail(mailbridge.New(mailSvc))

	connectors.RegisterRoutes(r, reg, publicURL)
	msgraph.RegisterRoutes(r, ms)
	google.RegisterRoutes(r, gp, publicURL)
	icloud.RegisterRoutes(r, icloud.NewRoutes(app, reg, icloud.Options{Discover: davDiscoverer(cfg)}))
	if cfg.Fake {
		fakes.RegisterRoutes(r, fakes.Default())
		fakes.RegisterAuthorize(r, fakes.Default())
	}
	if m := jobs.Get(app); m != nil {
		connectors.RegisterJobs(m, reg)
		msgraph.RegisterJobs(m, ms)
		// A restart must not stop the polling: every connector gets its next check, and live-only mirrors are filled.
		if err := reg.Resume(context.Background()); err != nil {
			log.Printf("[connectors] resume: %v", err)
		}
	}
	return reg
}

// davDiscoverer finds the CalDAV and CardDAV servers of an address for POST /api/connect/caldav: over DNS and HTTP through
// netguard, or with HARBOUR_FAKE=1 from the table the fake mail discovery uses (no network).
func davDiscoverer(cfg config.Config) icloud.Discoverer {
	if cfg.Fake {
		return fakeDAV{seed.MailDiscover()}
	}
	return discover.New(netguard.NewClient(netguard.Options{Timeout: 5 * time.Second}), discover.Options{})
}

// fakeDAV answers from discover.Fixed: the DAV addresses of a fake domain are part of its settings.
type fakeDAV struct{ discover.Fixed }

func (f fakeDAV) DAV(ctx context.Context, address string) discover.DAV {
	if s, err := f.Fixed.Discover(ctx, address); err == nil {
		return s.DAV
	}
	return discover.DAV{}
}
