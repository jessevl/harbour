// @file move.go
// @description Move into Harbour: the connector-move job copies a connector's calendars and contacts into new local collections once, and from then on they are kept here. The provider is never written to.
// Used by: jobs.go (connector-move), routes.go (POST /api/connectors/{id}/move).
//
// Calendars become new local calendars of the owner (same name, hue and visibility rules), contacts go into the owner's
// Only mine book, not filed. Each object keeps its text, UID and X-HARBOUR lines. A target calendar is found again on a
// rerun by the marker `moved:<source collection id>` in its `remote` column, and objects whose UID is already there are
// skipped, so a failed move can simply be run again. When it ends the connector's permission for each moved kind is
// `none` and its collections of that kind are gone; a connector with nothing left is removed.
package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/jobs"
	"harbour/internal/visibility"
)

// JobMove is the job type of Move into Harbour.
const JobMove = "connector-move"

// ErrMoveRunning: a move of this connector is already running (409).
var ErrMoveRunning = errors.New("connectors: a move is already running")

// moveEvery is how often (in objects) the progress is reported.
const moveEvery = 25

// Moving is the `moving` field of a connector while a move runs.
type Moving struct {
	Job   string `json:"job"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

type movePayload struct {
	Calendar bool `json:"calendar"`
	Contacts bool `json:"contacts"`
}

func (r *Registry) movingOf(id string) *Moving {
	r.mu.Lock()
	defer r.mu.Unlock()
	if m := r.moving[id]; m != nil {
		c := *m
		return &c
	}
	return nil
}

func (r *Registry) setMoving(rec *core.Record, m *Moving) {
	r.mu.Lock()
	if m == nil {
		delete(r.moving, rec.Id)
	} else {
		c := *m
		r.moving[rec.Id] = &c
	}
	r.mu.Unlock()
	r.publish(rec, false)
}

// StartMove queues the move of the chosen kinds and returns the job's id.
func (r *Registry) StartMove(ctx context.Context, rec *core.Record, calendar, contacts bool) (string, error) {
	if !calendar && !contacts {
		return "", &ValidationError{Field: "calendar", Message: "choose calendars, contacts or both"}
	}
	m := jobs.Get(r.app)
	if m == nil {
		return "", errors.New("the job queue is not running")
	}
	if r.movingOf(rec.Id) != nil {
		return "", ErrMoveRunning
	}
	total, err := r.moveTotal(rec, calendar, contacts)
	if err != nil {
		return "", err
	}
	payload, _ := json.Marshal(movePayload{Calendar: calendar, Contacts: contacts})
	id := core.GenerateDefaultRandomId()
	created, err := m.EnqueueSpec(ctx, jobs.Spec{ID: id, Type: JobMove, Target: rec.Id, Owner: rec.GetString("user"), Payload: string(payload)})
	if err != nil {
		return "", err
	}
	if !created {
		return "", ErrMoveRunning
	}
	m.SetProgress(id, 0, total)
	r.setMoving(rec, &Moving{Job: id, Total: total})
	return id, nil
}

func (r *Registry) moveSources(rec *core.Record, calendar, contacts bool) ([]collRow, error) {
	colls, err := r.collections(rec.Id)
	if err != nil {
		return nil, err
	}
	var out []collRow
	for _, c := range colls {
		if strings.HasPrefix(c.Remote, "moved:") || c.Remote == "" {
			continue
		}
		if (c.Kind == "calendar" && calendar) || (c.Kind == "addressbook" && contacts) {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r *Registry) moveTotal(rec *core.Record, calendar, contacts bool) (int, error) {
	srcs, err := r.moveSources(rec, calendar, contacts)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, c := range srcs {
		if rec.GetString("copyMode") == "live" {
			total += r.live.Count(c.ID)
		} else {
			total += r.countLive(c.ID)
		}
	}
	return total, nil
}

// runMove is the connector-move job.
func (r *Registry) runMove(ctx context.Context, job jobs.Job) error {
	var pl movePayload
	_ = json.Unmarshal([]byte(job.Payload), &pl)
	unlock := r.lock(job.Target)
	defer unlock()
	rec, err := r.load(job.Target)
	if errors.Is(err, ErrNoConnector) {
		return nil
	}
	if err != nil {
		return err
	}
	mgr := jobs.Get(r.app)
	srcs, err := r.moveSources(rec, pl.Calendar, pl.Contacts)
	if err != nil {
		return err
	}
	live := rec.GetString("copyMode") == "live"
	if live { // fill the mirror once more so the move copies what the provider has now; this only reads
		if conn, p, err := r.openConn(rec); err == nil {
			for _, c := range srcs {
				if _, err := r.live.refresh(ctx, rec, conn, p, c); err != nil {
					r.setMoving(rec, nil)
					return err
				}
			}
		}
	}
	total, _ := r.moveTotal(rec, pl.Calendar, pl.Contacts)
	done := 0
	report := func() {
		if mgr != nil {
			mgr.SetProgress(job.ID, done, total)
		}
		r.setMoving(rec, &Moving{Job: job.ID, Done: done, Total: total})
		if r.opts.OnProgress != nil {
			r.opts.OnProgress(rec.Id, done, total)
		}
	}
	report()
	for _, src := range srcs {
		target, err := r.moveTarget(ctx, rec, src)
		if err != nil {
			r.setMoving(rec, nil)
			return err
		}
		objs, err := r.moveObjects(ctx, rec, src, live)
		if err != nil {
			r.setMoving(rec, nil)
			return err
		}
		for _, o := range objs {
			if ctx.Err() != nil {
				r.setMoving(rec, nil)
				return ctx.Err()
			}
			if _, err := r.store.ObjectByUID(ctx, target.ID, o.UID); err == nil {
				done++
				continue
			} else if !errors.Is(err, calstore.ErrNotFound) {
				r.setMoving(rec, nil)
				return err
			}
			ext := ".ics"
			if src.Kind == "addressbook" {
				ext = ".vcf"
			}
			href := hrefFor(o.UID, src.Kind)
			if _, err := r.store.Put(ctx, target.ID, strings.TrimSuffix(href, ext)+ext, o.Data, calstore.PutOptions{Via: "job"}); err != nil {
				var uidc *calstore.UIDConflictError
				var inv *calstore.InvalidError
				if !errors.As(err, &uidc) && !errors.As(err, &inv) {
					r.setMoving(rec, nil)
					return fmt.Errorf("copy %s: %w", o.Href, err)
				}
			}
			done++
			if done%moveEvery == 0 {
				report()
			}
		}
	}
	report()
	err = r.finishMove(ctx, rec, pl, srcs)
	r.setMoving(rec, nil)
	return err
}

type moveObj struct {
	Href, UID string
	Data      []byte
}

func (r *Registry) moveObjects(ctx context.Context, rec *core.Record, src collRow, live bool) ([]moveObj, error) {
	if live {
		list, err := r.live.List(ctx, rec.GetString("user"), &calstore.Collection{ID: src.ID})
		if err != nil {
			return nil, err
		}
		out := make([]moveObj, len(list))
		for i, o := range list {
			out[i] = moveObj{Href: o.Href, UID: o.UID, Data: o.Data}
		}
		return out, nil
	}
	list, err := r.store.List(ctx, src.ID, true)
	if err != nil {
		return nil, err
	}
	out := make([]moveObj, len(list))
	for i, o := range list {
		out[i] = moveObj{Href: o.Href, UID: o.UID, Data: o.Data}
	}
	return out, nil
}

// moveTarget finds or makes the local collection a source moves into.
func (r *Registry) moveTarget(ctx context.Context, rec *core.Record, src collRow) (*calstore.Collection, error) {
	owner := rec.GetString("user")
	if src.Kind == "addressbook" {
		return r.store.CollectionBySlug(ctx, owner, "addressbook", "contacts")
	}
	var id string
	err := r.app.DB().NewQuery("SELECT id FROM dav_collections WHERE remote = {:m} AND owner = {:o}").Bind(dbx.Params{"m": "moved:" + src.ID, "o": owner}).Row(&id)
	if err == nil {
		return r.store.Collection(ctx, id)
	}
	from, err := r.store.Collection(ctx, src.ID)
	if err != nil {
		return nil, err
	}
	c, err := r.newCollection(ctx, calstore.Collection{Owner: owner, Kind: "calendar", Component: "VEVENT", Name: from.Name, Hue: from.Hue, Order: 12,
		Source: "local", Remote: "moved:" + src.ID, Work: from.Work, LeaveOut: from.LeaveOut})
	if err != nil {
		return nil, err
	}
	rules, err := r.vis.Rules(ctx, src.ID)
	if err != nil {
		return nil, err
	}
	changes := make([]visibility.RuleChange, 0, len(rules))
	for _, rule := range rules {
		l := rule.Level
		changes = append(changes, visibility.RuleChange{Viewer: rule.Viewer, Level: &l})
	}
	if len(changes) > 0 {
		if err := r.vis.SetRules(ctx, c.ID, changes, nil); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// finishMove sets the moved kinds to `none`, removes their connected collections, and removes a connector with nothing left.
func (r *Registry) finishMove(ctx context.Context, rec *core.Record, pl movePayload, srcs []collRow) error {
	for _, c := range srcs {
		if err := r.dropCollection(ctx, c.ID); err != nil {
			return err
		}
	}
	perms := permissionsOf(rec)
	if pl.Calendar {
		perms.Calendar = "none"
	}
	if pl.Contacts {
		perms.Contacts = "none"
	}
	known := knownOf(rec)
	kept := known[:0]
	for _, k := range known {
		if (k.Kind == "calendar" && pl.Calendar) || (k.Kind == "addressbook" && pl.Contacts) {
			continue
		}
		kept = append(kept, k)
	}
	rec.Set("permissions", perms)
	rec.Set("remotes", kept)
	if perms.Calendar == "none" && perms.Contacts == "none" && !perms.Mail {
		return r.removeConnector(ctx, rec)
	}
	return r.app.Save(rec)
}
