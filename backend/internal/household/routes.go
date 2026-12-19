// @file routes.go
// @description Route registration of the household package and the helpers its handlers share.
// Used by: internal/server (registerRoutes, the single place that calls it).
//
// The routes are the ones of docs/api/household.md: setup, the household, people, invitations.
package household

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/realtime"
)

// Options are the settings the handlers need.
type Options struct {
	// PublicURL is HARBOUR_PUBLIC_URL; invitation links start with it. Empty falls back to the household's own
	// public URL and then to the host of the request.
	PublicURL string
	// SetupToken is HARBOUR_SETUP_TOKEN (Yard's claim). Empty leaves first run as it always was.
	SetupToken string
	// Managed is true when Yard manages this Harbour: adults come from Yard, so adding an adult, an invitation
	// and an adult's name and role are closed here, and only the owner signs in with a password.
	Managed bool
	// SetupSecret is the one-time secret the server generated at start while no household exists and no other way of
	// making the first admin is configured. The ordinary POST /api/setup then needs it in X-Setup-Token until
	// SetupSecretExpires. Empty leaves the ordinary setup open (unit tests of this package).
	SetupSecret        string
	SetupSecretExpires time.Time
	// Departures is the clean-up run before a person is removed (departures.go); nil runs none.
	Departures *Departures
	// ZoneChanged starts the rebuild of what was derived from the household's zone, inside the transaction that saves
	// the new zone (app is that transaction), and returns the id of the job that does it. Nil starts nothing.
	ZoneChanged func(ctx context.Context, app core.App) (jobID string, err error)
}

// RegisterRoutes binds the household endpoints.
func RegisterRoutes(r *router.Router[*core.RequestEvent], opts Options) {
	r.GET("/api/setup", needsSetup)
	guard := newTokenGuard(opts.SetupToken)
	ordinary := guard
	if ordinary == nil {
		ordinary = newSecretGuard(opts.SetupSecret, opts.SetupSecretExpires)
	}
	r.POST("/api/setup", setup(ordinary))
	r.POST("/api/setup/claim", claim(guard).Claim)
	r.GET("/api/claim/{token}", showClaim(opts))
	r.POST("/api/claim/{token}/accept", acceptClaim(opts))

	r.GET("/api/household", getHousehold)
	r.PATCH("/api/household", patchHousehold(opts))

	r.POST("/api/household/people", addPerson(opts))
	r.PATCH("/api/household/people/{id}", patchPerson(opts))
	r.DELETE("/api/household/people/{id}", deletePerson(opts))
	r.POST("/api/household/people/{id}/invitation", invite(opts))

	r.PUT("/api/me/onboarding", putOnboarding)
	r.POST("/api/account/password", changePassword(opts))
	r.POST("/api/account/sign-out-everywhere", signOutEverywhere)

	r.GET("/api/invitations/{token}", showInvitation)
	r.POST("/api/invitations/{token}/accept", acceptInvitation(opts))
}

// Changed tells open screens the household changed (people pushed by Yard come in without a request of a person).
func Changed(app core.App) { publish(app) }

// managedClosed is the 403 of something Yard owns while Harbour is managed.
func managedClosed(msg string) error { return router.NewForbiddenError(msg, nil) }

// fail returns err as it is when it is an API error and answers 500 for anything else.
func fail(e *core.RequestEvent, err error) error {
	var apiErr *router.ApiError
	if errors.As(err, &apiErr) {
		return apiErr
	}
	return e.InternalServerError("", err)
}

// publish tells open screens the household changed. It runs after the change is saved and never fails the request.
func publish(app core.App) {
	if len(app.SubscriptionsBroker().Clients()) == 0 {
		return
	}
	h, err := Get(app)
	if err != nil {
		log.Printf("[household] publish: %v", err)
		return
	}
	people, err := People(app)
	if err != nil {
		log.Printf("[household] publish: %v", err)
		return
	}
	realtime.Publish(app, realtime.TopicHousehold, func(viewer *core.Record) (any, bool) {
		return map[string]any{"action": "update", "household": BuildView(h, people, viewer)}, true
	})
}

func getHousehold(e *core.RequestEvent) error {
	if _, err := Require(e); err != nil {
		return err
	}
	v, err := Load(e.App, e.Auth)
	if errors.Is(err, ErrNoHousehold) {
		return e.NotFoundError("The household is not set up yet.", nil)
	}
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, v)
}

// patchedHousehold is the answer of PATCH /api/household: the household, and the job rebuilding what followed the old
// zone when the zone changed.
type patchedHousehold struct {
	View
	ZoneJob string `json:"zoneJob,omitempty"`
}

func patchHousehold(opts Options) func(e *core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		if _, err := RequireAdmin(e); err != nil {
			return err
		}
		var body struct {
			Name     *string `json:"name"`
			TimeZone *string `json:"timeZone"`
		}
		if err := e.BindBody(&body); err != nil {
			return e.BadRequestError("Invalid request body.", err)
		}
		h, err := Get(e.App)
		if errors.Is(err, ErrNoHousehold) {
			return e.NotFoundError("The household is not set up yet.", nil)
		}
		if err != nil {
			return fail(e, err)
		}
		if body.Name != nil {
			if err := checkName(strings.TrimSpace(*body.Name)); err != nil {
				return err
			}
			h.Set("name", strings.TrimSpace(*body.Name))
		}
		zoneChanged := false
		if body.TimeZone != nil {
			if err := checkTimeZone(*body.TimeZone); err != nil {
				return err
			}
			zoneChanged = *body.TimeZone != h.GetString("timeZone")
			h.Set("timeZone", *body.TimeZone)
		}
		var out patchedHousehold
		err = e.App.RunInTransaction(func(tx core.App) error {
			if err := tx.Save(h); err != nil {
				return saveError("save household", err)
			}
			if zoneChanged && opts.ZoneChanged != nil {
				id, err := opts.ZoneChanged(e.Request.Context(), tx)
				if err != nil {
					return fmt.Errorf("start the zone rebuild: %w", err)
				}
				out.ZoneJob = id
			}
			return nil
		})
		if err != nil {
			return fail(e, err)
		}
		publish(e.App)
		if out.View, err = Load(e.App, e.Auth); err != nil {
			return fail(e, err)
		}
		return e.JSON(http.StatusOK, out)
	}
}
