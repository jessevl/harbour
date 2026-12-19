// @file pullpush.go
// @description Copy mode for one collection: pull what changed at the provider into calstore (Via "connector"), then push what changed in Harbour since the last push; a 412 on push is not retried, an object the provider refuses for good is set aside, and the provider wins a conflict.
// Used by: sync.go.
//
// connector_items records, per object, the provider's id and version and the ETag Harbour last synced. An object whose
// current ETag differs from the recorded one was changed in Harbour since; if the provider also sent a different text,
// both sides changed and the provider's version is kept with a line in the history.
package connectors

import (
	"context"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
)

const pushBatch = 200

func (r *Registry) syncCollection(ctx context.Context, rec *core.Record, conn *Conn, p Provider, cr collRow, canPush bool) (Stats, error) {
	rem := Remote{ID: cr.Remote, Kind: cr.Kind}
	cur := r.cursorOf(cr.ID)
	res, err := p.Pull(ctx, conn, rem, cur.Cursor)
	if errors.Is(err, ErrCursorExpired) {
		res, err = p.Pull(ctx, conn, rem, "")
	}
	if err != nil {
		return Stats{}, err
	}
	st := Stats{Status: res.Status}
	if res.Full && !res.NotModified {
		note, err := r.guardEmpty(rec, cr, len(res.Changes))
		if err != nil {
			return st, err
		}
		st.add(Stats{Note: note})
	}
	if res.Feed != nil {
		r.keepFeed(rec, res.Feed)
	}
	if !res.NotModified {
		s, err := r.applyPulling(ctx, rec, cr, res)
		st.add(s)
		if err != nil {
			return st, err
		}
	}
	if res.Cursor != "" || res.Full {
		cur.Cursor = res.Cursor
	}
	if canPush && rec.GetString("provider") != "ics" {
		since, s, err := r.pushChanges(ctx, rec, conn, p, rem, cr, cur.PushedModseq)
		st.add(s)
		cur.PushedModseq = since
		if err != nil {
			_ = r.saveCursor(cr.ID, rec.Id, cur, false)
			return st, err
		}
	}
	if !res.NotModified {
		if n := r.countLive(cr.ID); n > maxObjects {
			return st, fmt.Errorf("%w: %d in %s", ErrTooMany, n, cr.Name)
		}
	}
	return st, r.saveCursor(cr.ID, rec.Id, cur, res.Full)
}

// emptyFor is how long a full listing must keep coming back empty before Harbour believes it and empties the copy.
const emptyFor = 24 * time.Hour

// guardEmpty checks a full listing of n objects before it is applied. A listing that is empty while Harbour holds objects
// of the collection deletes all of them, and a feed's publisher or a provider can answer like that for a moment (an
// empty VCALENDAR during a redeploy): it fails the check and keeps the copy, until it has come back empty for emptyFor.
// The first empty answer is remembered on the collection's Known entry (saved with the connector by fail or succeed).
func (r *Registry) guardEmpty(rec *core.Record, cr collRow, n int) (string, error) {
	known := knownOf(rec)
	idx := -1
	for i, k := range known {
		if k.ID == cr.Remote {
			idx = i
		}
	}
	if idx < 0 {
		known = append(known, Known{ID: cr.Remote, Kind: cr.Kind, Name: cr.Name, Hue: "gray", Selected: true})
		idx = len(known) - 1
	}
	k := &known[idx]
	if n > 0 || r.countItems(cr.ID) == 0 {
		if k.EmptySince != "" {
			k.EmptySince = ""
			rec.Set("remotes", known)
		}
		return "", nil
	}
	now := r.Now()
	since, err := time.Parse(time.RFC3339, k.EmptySince)
	if err != nil {
		k.EmptySince = now.UTC().Format(time.RFC3339)
		rec.Set("remotes", known)
		since = now
	}
	if now.Sub(since) < emptyFor {
		r.app.Logger().Warn("connector: a full listing came back empty; the copy is kept", "connector", rec.Id, "collection", cr.ID, "since", k.EmptySince)
		return "", fmt.Errorf("%w: %s came back empty", ErrIncomplete, cr.Name)
	}
	k.EmptySince = ""
	rec.Set("remotes", known)
	r.app.Logger().Warn("connector: a full listing has been empty for a day; the copy is emptied", "connector", rec.Id, "collection", cr.ID)
	return fmt.Sprintf("%s has been empty since %s; its events are removed here too", cr.Name, since.In(r.zone()).Format("2 January 15:04")), nil
}

func (r *Registry) countItems(collection string) int {
	var n int
	_ = r.app.DB().NewQuery("SELECT COUNT(*) FROM connector_items WHERE collection = {:c}").Bind(map[string]any{"c": collection}).Row(&n)
	return n
}

func (r *Registry) countLive(collection string) int {
	var n int
	_ = r.app.DB().NewQuery("SELECT COUNT(*) FROM dav_objects WHERE collection = {:c} AND deletedAt = ''").Bind(map[string]any{"c": collection}).Row(&n)
	return n
}

// applyPulling is applyPull with the collection marked as being written by the connector, so the notifier does not queue
// a push for the pull's own writes. The mark is cleared even when applyPull panics.
func (r *Registry) applyPulling(ctx context.Context, rec *core.Record, cr collRow, res PullResult) (Stats, error) {
	r.enterPull(cr.ID, 1)
	defer r.enterPull(cr.ID, -1)
	return r.applyPull(ctx, rec, cr, res)
}

// applyPull stores the provider's changes.
func (r *Registry) applyPull(ctx context.Context, rec *core.Record, cr collRow, res PullResult) (Stats, error) {
	var st Stats
	seen := map[string]bool{}
	name := displayName(rec)
	for _, ch := range res.Changes {
		it, err := r.itemByRemote(cr.ID, ch.RemoteID)
		if err != nil {
			return st, err
		}
		if ch.Deleted {
			if it == nil {
				continue
			}
			if err := r.store.DeleteVia(ctx, cr.ID, it.Href, "", "connector"); err != nil && !errors.Is(err, calstore.ErrNotFound) {
				return st, fmt.Errorf("delete %s: %w", it.Href, err)
			}
			r.dropItem(cr.ID, it.Href)
			st.Removed++
			continue
		}
		seen[ch.RemoteID] = true
		if it != nil && ch.Version != "" && it.Version == ch.Version {
			continue // the echo of what was synced already (a provider lists its own changes back): nothing new, and a delete here must not be undone
		}
		href := hrefFor(ch.RemoteID, cr.Kind)
		localChanged := false
		if it != nil {
			href = it.Href
			if obj, err := r.store.Object(ctx, cr.ID, href); err == nil {
				localChanged = it.LocalEtag != "" && obj.ETag != it.LocalEtag
			} else if errors.Is(err, calstore.ErrNotFound) {
				localChanged = it.LocalEtag != "" // deleted in Harbour since; the provider's version comes back
			}
		}
		put, err := r.store.Put(ctx, cr.ID, href, ch.Data, calstore.PutOptions{Via: "connector"})
		if it != nil && isUIDChange(err) { // made in Harbour, created at the provider with its own UID: ours stays
			if fixed, ok := r.withStoredUID(ctx, cr.ID, href, ch.Data); ok {
				put, err = r.store.Put(ctx, cr.ID, href, fixed, calstore.PutOptions{Via: "connector"})
			}
		}
		var inv *calstore.InvalidError
		var uidc *calstore.UIDConflictError
		switch {
		case errors.As(err, &inv), errors.As(err, &uidc):
			st.add(Stats{Note: "skipped an object " + name + " sent that Harbour cannot keep"})
			continue
		case err != nil:
			return st, fmt.Errorf("store %s: %w", href, err)
		}
		if err := r.saveItem(item{Collection: cr.ID, Href: href, Connector: rec.Id, RemoteID: ch.RemoteID, Version: ch.Version, LocalEtag: put.Object.ETag}); err != nil {
			return st, err
		}
		switch {
		case put.Unchanged:
		case put.Created:
			st.Added++
		default:
			st.Changed++
			if localChanged {
				st.add(Stats{Note: "Changed at " + name + " and here; " + name + "'s version kept"})
			}
		}
	}
	if res.Full {
		items, err := r.items(cr.ID)
		if err != nil {
			return st, err
		}
		for _, it := range items {
			if seen[it.RemoteID] {
				continue
			}
			if err := r.store.DeleteVia(ctx, cr.ID, it.Href, "", "connector"); err != nil && !errors.Is(err, calstore.ErrNotFound) {
				return st, fmt.Errorf("delete %s: %w", it.Href, err)
			}
			r.dropItem(cr.ID, it.Href)
			st.Removed++
		}
	}
	return st, nil
}

// pushChanges sends the objects changed in Harbour since the push mark and returns the new mark. The pull's own writes
// are skipped (their ETag is the recorded one). A 412 is left for the next pull, which brings the provider's version. An
// object the provider refuses for good (RefusedError) is set aside with a line in the history and stays as it is in Harbour.
func (r *Registry) pushChanges(ctx context.Context, rec *core.Record, conn *Conn, p Provider, rem Remote, cr collRow, since int64) (int64, Stats, error) {
	var st Stats
	for {
		objs, last, more, err := r.store.Changes(ctx, cr.ID, since, pushBatch)
		if err != nil {
			return since, st, err
		}
		for _, o := range objs {
			it, err := r.itemByHref(cr.ID, o.Href)
			if err != nil {
				return since, st, err
			}
			op := PushOp{Data: o.Data}
			switch {
			case o.Deleted && it == nil:
				continue
			case o.Deleted:
				op.Kind, op.RemoteID, op.IfVersion = "delete", it.RemoteID, it.Version
			case it != nil && it.LocalEtag == o.ETag:
				continue
			case it != nil:
				op.Kind, op.RemoteID, op.IfVersion = "update", it.RemoteID, it.Version
			default:
				op.Kind = "create"
			}
			id, version, err := p.Push(ctx, conn, rem, op)
			if errors.Is(err, ErrPreconditionRemote) {
				st.add(Stats{Note: displayName(rec) + " changed while Harbour was sending; its version comes next check"})
				continue
			}
			var refused *RefusedError
			if errors.As(err, &refused) {
				// Sending it again gets the same answer: set it aside so the objects after it (and the next collections)
				// still sync. The push mark moves past it; a later change to it in Harbour sends it again.
				r.app.Logger().Warn("connector: the provider refused a change", "connector", rec.Id, "collection", cr.ID, "href", o.Href,
					"kind", op.Kind, "status", refused.Status, "reason", refused.Reason)
				st.add(Stats{Note: refusedNote(rec, cr, o.Href, op.Kind, refused)})
				continue
			}
			if errors.Is(err, ErrUnmappable) {
				// The same object fails the same way on every check: set it aside like a refusal.
				r.app.Logger().Warn("connector: an object cannot be mapped", "connector", rec.Id, "collection", cr.ID, "href", o.Href, "kind", op.Kind)
				st.add(Stats{Note: displayName(rec) + " could not turn " + o.Href + " in " + cr.Name + " into its format; Harbour keeps it and sends it again when it changes"})
				continue
			}
			if err != nil {
				return since, st, err
			}
			if o.Deleted {
				r.dropItem(cr.ID, o.Href)
				st.Removed++
				continue
			}
			if err := r.saveItem(item{Collection: cr.ID, Href: o.Href, Connector: rec.Id, RemoteID: id, Version: version, LocalEtag: o.ETag}); err != nil {
				return since, st, err
			}
			if op.Kind == "create" {
				st.Added++
			} else {
				st.Changed++
			}
		}
		since = last
		if !more {
			return since, st, nil
		}
	}
}

// refusedNote is the history line of a change the provider refused: which object, in which calendar or book, and the
// provider's status and reason code (never its message, never the object's text).
func refusedNote(rec *core.Record, cr collRow, href, kind string, ref *RefusedError) string {
	code := fmt.Sprint(ref.Status)
	if ref.Reason != "" {
		code += " " + ref.Reason
	}
	name := displayName(rec)
	switch kind {
	case "create":
		return fmt.Sprintf("%s refused the new %s in %s (%s); it is kept in Harbour only and sent again when it changes", name, href, cr.Name, code)
	case "delete":
		return fmt.Sprintf("%s refused the delete of %s in %s (%s); it stays deleted in Harbour", name, href, cr.Name, code)
	}
	return fmt.Sprintf("%s refused a change to %s in %s (%s); Harbour keeps its version and sends it again when it changes", name, href, cr.Name, code)
}
