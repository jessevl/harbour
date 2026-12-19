// @file patch.go
// @description Changing a connector (PATCH /api/connectors/{id}): its name, what Harbour may do at the provider, the copy mode, where new events go, what the family sees, the schedule, which calendars and books are kept, and a feed's link; and the connector-mode job that switches between keeping a copy and live-only.
// Used by: routes.go (PATCH), jobs.go (connector-mode).
//
// Turning a permission to `none` removes that kind's collections and their copies here, never at the provider. A change
// of what the family sees writes the `role:adult` rule of each calendar of the connector (kids stay capped at busy).
package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/jobs"
	"harbour/internal/visibility"
)

// JobMode is the job type of a copy-mode change.
const JobMode = "connector-mode"

// PatchInput is the body of PATCH /api/connectors/{id}. Nil leaves a field alone.
type PatchInput struct {
	Label       *string `json:"label"`
	Permissions *struct {
		Calendar *string `json:"calendar"`
		Contacts *string `json:"contacts"`
	} `json:"permissions"`
	CopyMode    *string   `json:"copyMode"`
	NewEventsTo *string   `json:"newEventsTo"`
	FamilyLevel *string   `json:"familyLevel"`
	Schedule    *Schedule `json:"schedule"`
	Collections []struct {
		ID       string `json:"id"`
		Selected bool   `json:"selected"`
	} `json:"collections"`
	URL *string `json:"url"`
}

func field(f, msg string) error { return &ValidationError{Field: f, Message: msg} }

// Patch applies the input to a connector.
func (r *Registry) Patch(ctx context.Context, id string, in PatchInput) error {
	if in.URL != nil {
		rec, err := r.load(id)
		if err != nil {
			return err
		}
		if rec.GetString("provider") != "ics" {
			return field("url", "only a calendar link has one")
		}
		if err := r.ReplaceFeedURL(ctx, rec, *in.URL); err != nil {
			return err
		}
	}
	unlock := r.lock(id)
	rec, err := r.load(id)
	if err != nil {
		unlock()
		return err
	}
	resync, err := r.patchLocked(ctx, rec, in)
	unlock()
	if err != nil {
		return err
	}
	if resync {
		_ = r.Kick(ctx, id)
	}
	return nil
}

func (r *Registry) patchLocked(ctx context.Context, rec *core.Record, in PatchInput) (resync bool, err error) {
	if in.Label != nil {
		l := strings.TrimSpace(*in.Label)
		if l == "" || len(l) > 100 {
			return false, field("label", "1 to 100 characters")
		}
		rec.Set("label", l)
		if rec.GetString("provider") == "ics" {
			// The feed's calendar carries the name too: the origin line and the calendar list read it.
			colls, err := r.collections(rec.Id)
			if err != nil {
				return false, err
			}
			for _, c := range colls {
				if _, err := r.store.UpdateCollection(ctx, c.ID, calstore.CollectionPatch{Name: &l}); err != nil {
					return false, fmt.Errorf("rename the feed's calendar: %w", err)
				}
			}
		}
	}
	if in.NewEventsTo != nil {
		if *in.NewEventsTo != "family" && *in.NewEventsTo != "account" {
			return false, field("newEventsTo", "family or account")
		}
		rec.Set("newEventsTo", *in.NewEventsTo)
	}
	if in.Schedule != nil {
		if err := checkSchedule(*in.Schedule); err != nil {
			return false, err
		}
		rec.Set("schedule", *in.Schedule)
		r.setTime(rec, "nextSyncAt", nextRun(r.Now(), *in.Schedule, r.zone(), in.Schedule.interval()))
		resync = true
	}
	if in.Permissions != nil {
		if rec.GetString("provider") == "ics" {
			return false, field("permissions", "a calendar link is always read-only")
		}
		if err := r.setPermissions(ctx, rec, in.Permissions.Calendar, in.Permissions.Contacts); err != nil {
			return false, err
		}
		resync = true
	}
	for _, c := range in.Collections {
		if err := r.setSelected(ctx, rec, c.ID, c.Selected); err != nil {
			return false, err
		}
		resync = true
	}
	if in.FamilyLevel != nil {
		l, err := visibility.ParseLevel(*in.FamilyLevel)
		if err != nil || (l != visibility.Busy && l != visibility.Titles && l != visibility.Everything) {
			return false, field("familyLevel", "busy, titles or everything")
		}
		colls, err := r.collections(rec.Id)
		if err != nil {
			return false, err
		}
		for _, c := range colls {
			if c.Kind == "calendar" && !isMovedMarker(c.Remote) {
				if err := r.vis.SetRules(ctx, c.ID, []visibility.RuleChange{{Viewer: "role:adult", Level: &l}}, nil); err != nil {
					return false, err
				}
			}
		}
	}
	if in.CopyMode != nil && *in.CopyMode != rec.GetString("copyMode") {
		if *in.CopyMode != "copy" && *in.CopyMode != "live" {
			return false, field("copyMode", "copy or live")
		}
		if rec.GetString("provider") == "ics" {
			return false, field("copyMode", "a calendar link is always kept as a copy")
		}
		rec.Set("copyMode", *in.CopyMode)
		if err := r.app.Save(rec); err != nil {
			return false, err
		}
		if m := jobs.Get(r.app); m != nil {
			payload, _ := json.Marshal(map[string]string{"mode": *in.CopyMode})
			if _, err := m.EnqueueSpec(ctx, jobs.Spec{Type: JobMode, Target: rec.Id, Owner: rec.GetString("user"), Payload: string(payload)}); err != nil {
				return false, err
			}
		}
		return false, nil
	}
	return resync, r.app.Save(rec)
}

// setPermissions applies new permissions. `none` removes the kind's collections and copies; leaving `none` selects the
// primary calendar or book again; read and write change who may write, so phones are told through the rule epoch.
func (r *Registry) setPermissions(ctx context.Context, rec *core.Record, calendar, contacts *string) error {
	perms := permissionsOf(rec)
	for _, c := range []struct {
		kind string
		now  *string
		cur  *string
	}{{"calendar", calendar, &perms.Calendar}, {"addressbook", contacts, &perms.Contacts}} {
		if c.now == nil {
			continue
		}
		switch *c.now {
		case "write", "read", "none":
		default:
			return field("permissions."+map[string]string{"calendar": "calendar", "addressbook": "contacts"}[c.kind], "write, read or none")
		}
		old := *c.cur
		*c.cur = *c.now
		colls, err := r.collections(rec.Id)
		if err != nil {
			return err
		}
		switch {
		case *c.now == "none" && old != "none":
			for _, col := range colls {
				if col.Kind == c.kind && !isMovedMarker(col.Remote) {
					if err := r.dropCollection(ctx, col.ID); err != nil {
						return err
					}
				}
			}
			known := knownOf(rec)
			for i := range known {
				if known[i].Kind == c.kind {
					known[i].Selected = false
				}
			}
			rec.Set("remotes", known)
		case old == "none" && *c.now != "none":
			known := knownOf(rec)
			for i := range known {
				if known[i].Kind == c.kind && known[i].Primary {
					known[i].Selected = true
				}
			}
			rec.Set("remotes", known)
			rec.Set("permissions", perms)
			for _, k := range known {
				if k.Kind == c.kind && k.Selected {
					if _, err := r.createCollection(ctx, rec, k); err != nil && !errors.Is(err, calstore.ErrExists) {
						return err
					}
				}
			}
		default:
			ids := []string{}
			for _, col := range colls {
				if col.Kind == c.kind && !isMovedMarker(col.Remote) {
					ids = append(ids, col.ID)
				}
			}
			if err := r.store.BumpRuleEpoch(ctx, ids...); err != nil {
				return err
			}
		}
	}
	rec.Set("permissions", perms)
	return nil
}

// setSelected keeps or drops one calendar or book of the provider. id is the collection's id, or "remote:<id>" for one
// that is only known.
func (r *Registry) setSelected(ctx context.Context, rec *core.Record, id string, selected bool) error {
	known := knownOf(rec)
	colls, err := r.collections(rec.Id)
	if err != nil {
		return err
	}
	remote := strings.TrimPrefix(id, "remote:")
	for _, c := range colls {
		if c.ID == id {
			remote = c.Remote
		}
	}
	idx := -1
	for i, k := range known {
		if k.ID == remote {
			idx = i
		}
	}
	if idx < 0 {
		return field("collections", "unknown calendar or book "+id)
	}
	have := ""
	for _, c := range colls {
		if c.Remote == remote {
			have = c.ID
		}
	}
	perm := permissionsOf(rec).Calendar
	if known[idx].Kind == "addressbook" {
		perm = permissionsOf(rec).Contacts
	}
	switch {
	case selected && have == "":
		if perm == "none" {
			return field("collections", "turn on what Harbour may do first")
		}
		if known[idx].Gone {
			return field("collections", displayName(rec)+" no longer lists this calendar or book")
		}
		known[idx].Selected = true
		if _, err := r.createCollection(ctx, rec, known[idx]); err != nil {
			return err
		}
	case !selected && have != "":
		known[idx].Selected = false
		if err := r.dropCollection(ctx, have); err != nil {
			return err
		}
	default:
		known[idx].Selected = selected
	}
	rec.Set("remotes", known)
	return nil
}

// runMode switches a connector between keeping a copy and live-only (the connector-mode job).
func (r *Registry) runMode(ctx context.Context, job jobs.Job) error {
	var pl struct {
		Mode string `json:"mode"`
	}
	_ = json.Unmarshal([]byte(job.Payload), &pl)
	unlock := r.lock(job.Target)
	rec, err := r.load(job.Target)
	if errors.Is(err, ErrNoConnector) {
		unlock()
		return nil
	}
	if err != nil {
		unlock()
		return err
	}
	colls, err := r.collections(rec.Id)
	if err != nil {
		unlock()
		return err
	}
	for _, c := range colls {
		if c.Remote == "" || isMovedMarker(c.Remote) {
			continue
		}
		patch := calstore.ConnectionPatch{Source: sourceFor(rec.GetString("provider")), Connector: rec.Id, Remote: c.Remote}
		if pl.Mode == "live" {
			if err := r.store.EmptyCollection(ctx, c.ID); err != nil {
				unlock()
				return fmt.Errorf("forget the copy: %w", err)
			}
			patch.Source, patch.Computed = "computed", calstore.RemoteKind
		} else {
			r.live.forget(c.ID)
		}
		r.forget(c.ID) // cursors and items belong to the old mode: the next check lists in full
		if err := r.store.SetConnection(ctx, c.ID, patch); err != nil {
			unlock()
			return err
		}
	}
	unlock()
	_, err = r.Sync(ctx, job.Target)
	if err != nil && !errors.Is(err, ErrUnreachable) && !errors.Is(err, ErrRevoked) {
		return err
	}
	return nil
}
