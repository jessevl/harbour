// @file hooks.go
// @description Hooks and jobs of the calendar: the users hooks that give every person their own collections, the meals hooks, and the dav-purge and term-exdates jobs.
// Used by: internal/server (Setup binds the hooks and registers the jobs).
package calendar

import (
	"context"
	"log"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/jobs"
)

// TombstoneAge is how long a deleted object keeps its row (dav.md, Sync).
const TombstoneAge = 90 * 24 * time.Hour

// RegisterHooks binds the hooks: a new person gets their own calendar (and an adult their address book), a person who
// becomes an adult gets the address book, and meals are validated and signed. The hooks use the event's app, which is the
// transaction when the person is saved inside one.
func RegisterHooks(app core.App) {
	ensure := func(e *core.RecordEvent) error {
		return calstore.New(e.App).EnsurePersonCollections(context.Background(), e.Record)
	}
	app.OnRecordAfterCreateSuccess("users").BindFunc(func(e *core.RecordEvent) error {
		if err := ensure(e); err != nil {
			return err
		}
		return e.Next()
	})
	app.OnRecordAfterUpdateSuccess("users").BindFunc(func(e *core.RecordEvent) error {
		if e.Record.GetString("role") == "adult" && e.Record.Original().GetString("role") != "adult" {
			if err := ensure(e); err != nil {
				return err
			}
		}
		return e.Next()
	})
	// A change of the term calendar setting rewrites the term days of every term-only event.
	app.OnRecordAfterUpdateSuccess("household").BindFunc(func(e *core.RecordEvent) error {
		if e.Record.GetString("settings") != e.Record.Original().GetString("settings") {
			if m := jobs.Get(e.App); m != nil {
				_, _ = m.Enqueue(context.Background(), "term-exdates", "", time.Time{})
			}
		}
		return e.Next()
	})
	RegisterMealHooks(app)
}

// RegisterJobs registers the term-exdates job and schedules the daily dav-purge (Recently deleted older than 30 days, then tombstones) and the nightly term rewrite (the
// window of 400 days moves with the calendar, and DAV writes to the term calendar are caught up here).
func RegisterJobs(app core.App, m *jobs.Manager, s *Service, alsoPurge func(context.Context) error) {
	m.Register("term-exdates", func(ctx context.Context, _ jobs.Job) error {
		_, err := s.RewriteTermEvents(ctx)
		return err
	}, jobs.Options{Timeout: 30 * time.Minute})
	jobs.Every(app, "dav-purge", "30 3 * * *", func() error {
		if alsoPurge != nil {
			if err := alsoPurge(context.Background()); err != nil {
				log.Printf("[calendar] purge: %v", err)
			}
		}
		if n, err := s.store.PurgeDeleted(context.Background(), calstore.KeepDeleted); err != nil {
			log.Printf("[calendar] purge recently deleted: %v", err)
		} else if n > 0 {
			log.Printf("[calendar] purged %d recently deleted events", n)
		}
		n, err := s.store.PurgeTombstones(context.Background(), TombstoneAge)
		if n > 0 {
			log.Printf("[calendar] purged %d tombstones", n)
		}
		return err
	})
	jobs.Every(app, "term-exdates", "40 3 * * *", func() error {
		_, err := s.RewriteTermEvents(context.Background())
		return err
	})
}

// enqueueTermJob asks for a rewrite of the term days; with no job manager (tests) it runs at once.
func (s *Service) enqueueTermJob(ctx context.Context) {
	if m := jobs.Get(s.app); m != nil {
		if _, err := m.Enqueue(ctx, "term-exdates", "", time.Time{}); err == nil {
			return
		}
	}
	if _, err := s.RewriteTermEvents(ctx); err != nil {
		log.Printf("[calendar] term days: %v", err)
	}
}
