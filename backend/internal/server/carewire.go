// @file carewire.go
// @description Wires push (web push with the standard library, VAPID key sealed with secrets) as care's notifier, its hook that ends a person's subscriptions with their sessions, the computed Care calendar, mail's closure action, and with HARBOUR_FAKE=1 the fake push service and its controls.
// Used by: routes.go (registerRoutes).
//
// The e-mail fallback of push goes through push.Mailer. It sends from a household mail account
// (mailwire.go).
package server

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/care"
	"harbour/internal/config"
	"harbour/internal/devices"
	"harbour/internal/jobs"
	"harbour/internal/mail"
	"harbour/internal/push"
	"harbour/internal/push/fakepush"
)

// wireCarePush registers push on top of the care service.
func wireCarePush(r *router.Router[*core.RequestEvent], app core.App, cfg config.Config, store *calstore.Store, mailSvc *mail.Service, careSvc *care.Service, cal *calendar.Service) {
	opts := push.Options{Public: devices.PublicURL(app, cfg.PublicURL), Address: careSvc.Address}
	opts.Mailer = noticeMailer{mailSvc}
	if cfg.Fake {
		fake := fakepush.New()
		opts.Client = &http.Client{Transport: fake.Transport()}
		opts.AllowHosts = []string{fakepush.Host}
		fakepush.RegisterRoutes(r, fake)
		registerFakeMailDelivery(r, app)
	}
	pushSvc := push.New(app, opts)
	careSvc.SetNotifier(care.PushNotifier{P: pushSvc})
	mailSvc.SetPush(pushSvc)
	cal.SetPush(pushSvc)
	calendar.RegisterReminderJobs(app, cal)
	push.RegisterRoutes(r, pushSvc)
	push.RegisterHooks(app)
	if m := jobs.Get(app); m != nil {
		push.RegisterJobs(m, pushSvc)
	}
	store.RegisterComputed("care", careSvc.Projection())
}
