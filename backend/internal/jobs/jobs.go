// @file jobs.go
// @description Harbour's binding of the durable job queue in Frameer's Go kit (github.com/jessevl/frameer/go/jobs):
// Job and Spec with Owner, the "owner" scope column, the slot background work leaves free, and GET /api/jobs/{id} for
// the person a job runs for and for admins.
// Used by: internal/server (the manager and its scheduled tasks), mail sync and send, connectors, care projection,
// contacts import, push retries, zone changes and exports.
//
// Jobs are rows, so they survive restarts. The worker pool never exceeds HARBOUR_JOB_WORKERS slots in total and
// `Options.Concurrency` per job type. Background types (a negative Priority: connector checks and moves) share all
// slots but one, so the jobs a person waits for (sending mail) always find one; `Options.Timeout` puts a deadline on a
// run. The queue itself (claiming, retries, progress, Every, the status route) is the kit's.
package jobs

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	kitjobs "github.com/jessevl/frameer/go/jobs"

	"harbour/internal/household"
)

// config is Harbour's: the owner column says whom a job runs for, and background types keep a slot free.
var config = kitjobs.Config{Scope: "owner", KeepSlot: true}

type (
	Options  = kitjobs.Options
	Progress = kitjobs.Progress
	Status   = kitjobs.Status
)

// Job is a claimed job as handlers see it; Owner is the kit's Scope.
type Job struct {
	ID, Type, Target, Owner, Payload string
	Attempt                          int // 1 for the first run
}

// Spec describes a job to enqueue. ID is optional; callers that must hand the job's id to a client choose it.
type Spec struct {
	ID, Type, Target, Owner, Payload string
	RunAfter                         time.Time
}

// Handler runs one job. Returning an error schedules a retry (or fails the job after MaxAttempts).
type Handler func(ctx context.Context, job Job) error

// Manager is the kit's manager with Harbour's Job and Spec.
type Manager struct{ *kitjobs.Manager }

// New creates the manager and makes it reachable through Get. workers is the global concurrency cap.
func New(app core.App, workers int) *Manager { return &Manager{kitjobs.New(app, workers, config)} }

// Get returns the manager created for the app, or nil.
func Get(app core.App) *Manager {
	if k := kitjobs.Get(app); k != nil {
		return &Manager{k}
	}
	return nil // callers test m != nil
}

// Register adds the handler for a job type. Call before Start.
func (m *Manager) Register(jobType string, h Handler, opts Options) {
	m.Manager.Register(jobType, func(ctx context.Context, j kitjobs.Job) error {
		return h(ctx, Job{ID: j.ID, Type: j.Type, Target: j.Target, Owner: j.Scope, Payload: j.Payload, Attempt: j.Attempt})
	}, opts)
}

// EnqueueSpec is Enqueue with an owner (the user the job runs for, or empty) and payload.
func (m *Manager) EnqueueSpec(ctx context.Context, s Spec) (bool, error) {
	return m.Manager.EnqueueSpec(ctx, s.kit())
}

// EnqueueNow queues the job, or moves a pending one with the same type and target to now.
func (m *Manager) EnqueueNow(ctx context.Context, s Spec) error {
	return m.Manager.EnqueueNow(ctx, s.kit())
}

// Enqueue inserts a job through any app (including a transaction app, so the job commits or rolls back with the
// caller's work). poke, if given, wakes workers.
func Enqueue(ctx context.Context, app core.App, now time.Time, s Spec, poke func()) (bool, error) {
	return config.Enqueue(ctx, app, now, s.kit(), poke)
}

// Every runs fn on the cron expression once the server is serving; errors and panics are logged.
func Every(app core.App, name, cron string, fn func() error) { kitjobs.Every(app, name, cron, fn) }

func (s Spec) kit() kitjobs.Spec {
	return kitjobs.Spec{ID: s.ID, Type: s.Type, Target: s.Target, Scope: s.Owner, Payload: s.Payload, RunAfter: s.RunAfter}
}

// RegisterRoutes binds GET /api/jobs/{id}. A job with no owner (a scheduled task) is an admin's to see; a job someone
// else owns is a 404, so its existence is not revealed.
func RegisterRoutes(r *router.Router[*core.RequestEvent]) {
	config.RegisterRoutes(r, func(e *core.RequestEvent, job kitjobs.Row) error {
		me, err := household.Require(e)
		if err != nil {
			return err
		}
		if job.Scope != me.ID && !(me.Role == household.RoleAdult && me.Admin) {
			return kitjobs.NotFound()
		}
		return nil
	}).BindFunc(func(e *core.RequestEvent) error { // signed in before the lookup, as before: 401 even for an unknown id
		if _, err := household.Require(e); err != nil {
			return err
		}
		return e.Next()
	})
}
