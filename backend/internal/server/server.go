// @file server.go
// @description Setup wires hooks, middleware, routes and background work onto a PocketBase app; cmd/harbour calls it once.
//
// Order matters in the OnServe hook: the secret key, the owner, the password reset, the owner's superuser and the public URL first, then the job manager, then the security
// middleware (so even the health response carries the headers), then the routes with the SPA fallback last.
// Used by: cmd/harbour.
package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	kitmw "github.com/jessevl/frameer/go/middleware"
	kitstatic "github.com/jessevl/frameer/go/static"

	"harbour/internal/backup"
	"harbour/internal/calendar"
	"harbour/internal/compass"
	"harbour/internal/config"
	"harbour/internal/household"
	"harbour/internal/jobs"
	"harbour/internal/secrets"
	"harbour/internal/seed"
	"harbour/internal/sessions"
	"harbour/internal/suite"
)

// Setup registers all of Harbour's hooks and, on serve, its middleware, routes and background workers.
func Setup(app core.App, cfg config.Config, version string) {
	if !cfg.Now.IsZero() {
		// HARBOUR_NOW with HARBOUR_FAKE=1: the e2e suite sits in the seed week.
		fixed := cfg.Now
		calendar.Now = func() time.Time { return fixed }
	}
	logMask.Register(app)
	managed := suite.New(cfg, app.Logger()) // nil when standalone
	household.RegisterHooksFor(app, managed.On())
	managed.RegisterHooks(app)
	bindSuperuserHomeOnly(app, managed)
	sess := sessions.New(app) // signed-in browsers: every token carries its session
	sess.RegisterHooks(app)
	backupSvc := backup.New(app)
	backupSvc.RegisterHooks(app)
	calendar.RegisterHooks(app)
	seed.RegisterHooks(app, cfg)
	mailSvc := newMailService(app, cfg)
	seed.RegisterMail(app, cfg, mailSvc) // after the household is seeded
	mailSvc.SetAI(compass.New(app, cfg.CompassURL, cfg.CompassToken))
	mailSvc.StartOnServe(app) // one sync worker per mail account
	manager := jobs.New(app, cfg.JobWorkers)
	jobs.Every(app, "harbour_jobs_prune", "45 3 * * *", manager.Prune)
	jobs.Every(app, "harbour_sessions_prune", "35 4 * * *", sess.Prune)

	// Before every other serve hook: the mail supervisor's sweep would drop the ledger of a missing files disk.
	app.OnServe().Bind(&hook.Handler[*core.ServeEvent]{
		Id:       "harbour_files_marker",
		Priority: -1000,
		Func: func(se *core.ServeEvent) error {
			if err := checkFilesMarker(app); err != nil {
				return fmt.Errorf("files marker: %w", err)
			}
			return se.Next()
		},
	})
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		// The key first: a backup taken before anything was sealed must still hold secret.key (restore drill).
		if _, err := secrets.ForApp(app); err != nil {
			return fmt.Errorf("secret key: %w", err)
		}
		log := app.Logger()
		if err := ensureOwner(app, log, cfg); err != nil {
			return fmt.Errorf("owner from the environment: %w", err)
		}
		listen := ""
		if se.Server != nil {
			listen = se.Server.Addr
		}
		if err := applySetupSecret(app, &cfg, listen); err != nil {
			return err
		}
		if err := resetAdminPassword(app, log, cfg, managed.On()); err != nil {
			return fmt.Errorf("password reset: %w", err)
		}
		if managed.On() {
			// Under Yard the database admin is its own account, off until Yard switches it on: no other superuser stays.
			if err := household.ManagedStart(app, log); err != nil {
				return fmt.Errorf("managed accounts: %w", err)
			}
		} else if err := ensureOwnerSuperuser(app, log); err != nil {
			return err
		}
		if err := applyPublicURL(app, cfg); err != nil {
			return fmt.Errorf("public url: %w", err)
		}
		warnPublicURL(app, log, cfg)
		if err := manager.Start(context.Background()); err != nil {
			return fmt.Errorf("start jobs: %w", err)
		}
		if managed.On() {
			// PocketBase would make a temporary installer superuser and print a /_/ link when none exists: never under Yard.
			se.InstallerFunc = nil
		} else {
			se.InstallerFunc = printInstallerLink
		}

		// Security first, so even the health response carries the headers.
		authLimiter, err := newAuthLimiter(app)
		if err != nil {
			return err
		}
		restrictCORS(se.Router, cfg)
		se.Router.BindFunc(securityMiddleware(app, cfg, authLimiter, managed))
		se.Router.Bind(sess.Middleware()) // right after PocketBase loads the token: a removed session's token counts as none
		se.Router.Bind(compressMiddleware())
		se.Router.BindFunc(kitmw.Health(version, nil))
		sessions.RegisterRoutes(se.Router, sess)
		backup.RegisterRoutes(se.Router, backupSvc)
		if err := registerRoutes(se.Router, app, cfg, managed, version, mailSvc, staticHandler(kitstatic.FrontendFS(cfg.FrontendDir))); err != nil {
			return err
		}
		return se.Next()
	})
	app.OnTerminate().BindFunc(func(e *core.TerminateEvent) error {
		manager.Stop()
		flushLimiters(app)
		return e.Next()
	})
}

// restrictCORS replaces PocketBase's CORS middleware, which answers "Access-Control-Allow-Origin: *" on every route
// by default. The app and the sitter page are served by Harbour itself, so browsers never call it cross-origin:
// with HARBOUR_PUBLIC_URL set only that origin is allowed, and without it no cross-origin call is (no CORS headers).
// Development keeps PocketBase's default, so a dev server on another port still works.
func restrictCORS(r *router.Router[*core.RequestEvent], cfg config.Config) {
	if cfg.Dev {
		return
	}
	r.Unbind(apis.DefaultCorsMiddlewareId)
	if cfg.PublicURL == "" {
		return
	}
	mw := apis.CORS(apis.CORSConfig{
		AllowOrigins: []string{cfg.PublicURL},
		AllowMethods: []string{http.MethodGet, http.MethodHead, http.MethodPut, http.MethodPatch, http.MethodPost, http.MethodDelete},
	})
	// Another id than PocketBase's: Unbind marked the routes made so far (its own) as excluding that one.
	mw.Id = "harbour_cors"
	r.Bind(mw)
}
