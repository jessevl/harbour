// @file live.go
// @description Live-only mode: collections computed from an in-memory mirror of the provider (calstore.Computed) whose writes go to the provider first through calstore.Remote and answer only once it has taken them.
// Used by: internal/server (store.RegisterComputed and RegisterRemote for "connector"), sync.go (refresh), internal/calendar (range, reachable).
//
// Nothing of a live-only collection is stored: the mirror is filled by each check and lives for the process. When the
// provider does not answer the collection is empty and reachable is false; a write then fails with
// calstore.ErrRemoteUnavailable (503) and changes nothing.
package connectors

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/calstore/vcard"
	"harbour/internal/contentline"
)

// Live is the live-only mode of a registry. It implements calstore.Computed and calstore.Remote.
type Live struct {
	r       *Registry
	mu      sync.RWMutex
	mirrors map[string]*mirror
}

type mirror struct {
	reachable bool
	objs      map[string]*liveObj // by href
}

type liveObj struct {
	remoteID, version string
	obj               calstore.ComputedObject
}

func newLive(r *Registry) *Live { return &Live{r: r, mirrors: map[string]*mirror{}} }

func (l *Live) forget(collection string) {
	l.mu.Lock()
	delete(l.mirrors, collection)
	l.mu.Unlock()
}

func (l *Live) get(collection string) *mirror {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.mirrors[collection]
}

// Reachable says whether the provider answered the last time; false before the first fill too.
func (l *Live) Reachable(collection string) bool {
	m := l.get(collection)
	return m != nil && m.reachable
}

// Count is the number of objects in the mirror.
func (l *Live) Count(collection string) int {
	m := l.get(collection)
	if m == nil {
		return 0
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(m.objs)
}

// Version implements calstore.Computed: a hash of what the mirror holds and whether it is reachable.
func (l *Live) Version(_ context.Context, _ string, c *calstore.Collection) (string, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	m := l.mirrors[c.ID]
	h := sha256.New()
	if m == nil {
		return "unfilled", nil
	}
	hrefs := make([]string, 0, len(m.objs))
	for href := range m.objs {
		hrefs = append(hrefs, href)
	}
	sort.Strings(hrefs)
	fmt.Fprintf(h, "r:%t;", m.reachable)
	for _, href := range hrefs {
		fmt.Fprintf(h, "%s:%s;", href, m.objs[href].obj.ETag)
	}
	return hex.EncodeToString(h.Sum(nil)[:12]), nil
}

// List implements calstore.Computed.
func (l *Live) List(_ context.Context, _ string, c *calstore.Collection) ([]calstore.ComputedObject, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	m := l.mirrors[c.ID]
	if m == nil {
		return nil, nil
	}
	out := make([]calstore.ComputedObject, 0, len(m.objs))
	for _, o := range m.objs {
		out = append(out, o.obj)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Href < out[j].Href })
	return out, nil
}

// build makes a mirror object from the provider's text.
func (l *Live) build(kind, href string, ch Change) (*liveObj, error) {
	root, err := contentline.Parse(contentline.Normalize(ch.Data))
	if err != nil {
		return nil, err
	}
	obj, err := l.object(kind, href, root)
	if err != nil {
		return nil, err
	}
	return &liveObj{remoteID: ch.RemoteID, version: ch.Version, obj: obj}, nil
}

func (l *Live) object(kind, href string, root *contentline.Component) (calstore.ComputedObject, error) {
	var (
		ix  calstore.Index
		uid string
		err error
	)
	if kind == "addressbook" {
		if err = vcard.Validate(root); err == nil {
			uid = vcard.UID(root)
			ix, err = vcard.ReadIndex(root, "NL")
		}
	} else {
		if err = ical.Validate(root, "VEVENT"); err == nil {
			uid = ical.UID(root)
			ix, err = ical.ReadIndex(root, l.r.zone())
		}
	}
	if err != nil {
		return calstore.ComputedObject{}, err
	}
	data := root.Bytes()
	return calstore.ComputedObject{Href: href, UID: uid, ETag: calstore.ETagOf(data), Data: data, Index: ix}, nil
}

// refresh fills a collection's mirror from the provider: a full listing each check. A provider that does not answer
// empties the mirror and marks it unreachable.
func (l *Live) refresh(ctx context.Context, rec *core.Record, conn *Conn, p Provider, cr collRow) (Stats, error) {
	res, err := p.Pull(ctx, conn, Remote{ID: cr.Remote, Kind: cr.Kind}, "")
	if err != nil {
		l.mu.Lock()
		l.mirrors[cr.ID] = &mirror{reachable: false, objs: map[string]*liveObj{}}
		l.mu.Unlock()
		return Stats{}, err
	}
	m := &mirror{reachable: true, objs: map[string]*liveObj{}}
	for _, ch := range res.Changes {
		if ch.Deleted {
			continue
		}
		href := hrefFor(ch.RemoteID, cr.Kind)
		o, err := l.build(cr.Kind, href, ch)
		if err != nil {
			continue // an object Harbour cannot read is left out, as a pull skips it
		}
		m.objs[href] = o
	}
	l.mu.Lock()
	old := l.mirrors[cr.ID]
	l.mirrors[cr.ID] = m
	l.mu.Unlock()
	st := Stats{Status: res.Status}
	if old == nil || !sameMirror(old, m) {
		st.Changed = len(m.objs)
	}
	return st, nil
}

func sameMirror(a, b *mirror) bool {
	if a.reachable != b.reachable || len(a.objs) != len(b.objs) {
		return false
	}
	for h, o := range a.objs {
		if p, ok := b.objs[h]; !ok || p.obj.ETag != o.obj.ETag {
			return false
		}
	}
	return true
}

// Put implements calstore.Remote: the provider takes the write first, then the mirror follows.
func (l *Live) Put(ctx context.Context, c *calstore.Collection, href string, data []byte, o calstore.PutOptions) (*calstore.PutResult, error) {
	root, err := contentline.Parse(contentline.Normalize(data))
	if err != nil {
		return nil, &calstore.InvalidError{Precondition: "valid-calendar-data", Message: err.Error()}
	}
	m := l.get(c.ID)
	var prev *liveObj
	if m != nil {
		l.mu.RLock()
		prev = m.objs[href]
		l.mu.RUnlock()
	}
	if prev != nil && o.Via == "dav" {
		if p, err := contentline.Parse(prev.obj.Data); err == nil {
			if c.Kind == "addressbook" {
				vcard.CarryOver(p, root)
			} else {
				ical.CarryOver(p, root)
			}
		}
	}
	obj, err := l.object(c.Kind, href, root)
	if err != nil {
		var inv *ical.InvalidError
		if errors.As(err, &inv) {
			return nil, &calstore.InvalidError{Precondition: inv.Precondition, Message: inv.Message}
		}
		return nil, &calstore.InvalidError{Precondition: "valid-calendar-data", Message: err.Error()}
	}
	if o.IfNoneMatch != "" && prev != nil {
		return nil, calstore.ErrPrecondition
	}
	if o.IfMatch != "" && (prev == nil || o.IfMatch != prev.obj.ETag && o.IfMatch != "*") {
		return nil, calstore.ErrPrecondition
	}
	op := PushOp{Kind: "create", Data: obj.Data}
	if prev != nil {
		op.Kind, op.RemoteID, op.IfVersion = "update", prev.remoteID, prev.version
		if prev.obj.UID != obj.UID {
			return nil, &calstore.InvalidError{Precondition: "valid-calendar-object-resource", Message: "a UID never changes"}
		}
	}
	id, version, err := l.push(ctx, c, op)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	if l.mirrors[c.ID] == nil {
		l.mirrors[c.ID] = &mirror{reachable: true, objs: map[string]*liveObj{}}
	}
	l.mirrors[c.ID].objs[href] = &liveObj{remoteID: id, version: version, obj: obj}
	l.mu.Unlock()
	return &calstore.PutResult{Created: prev == nil, Object: &calstore.Object{Collection: c.ID, Href: href, UID: obj.UID, Component: c.Component,
		ETag: obj.ETag, Data: obj.Data, Index: obj.Index}}, nil
}

// Delete implements calstore.Remote.
func (l *Live) Delete(ctx context.Context, c *calstore.Collection, href, ifMatch string) error {
	m := l.get(c.ID)
	if m == nil {
		return calstore.ErrNotFound
	}
	l.mu.RLock()
	prev := m.objs[href]
	l.mu.RUnlock()
	if prev == nil {
		return calstore.ErrNotFound
	}
	if ifMatch != "" && ifMatch != "*" && ifMatch != prev.obj.ETag {
		return calstore.ErrPrecondition
	}
	if _, _, err := l.push(ctx, c, PushOp{Kind: "delete", RemoteID: prev.remoteID, IfVersion: prev.version}); err != nil {
		return err
	}
	l.mu.Lock()
	delete(m.objs, href)
	l.mu.Unlock()
	return nil
}

// push sends one write to the provider and maps the answer to what calstore callers understand. Anything but a
// definite "no" because of a stale version is the provider not answering: nothing was changed.
func (l *Live) push(ctx context.Context, c *calstore.Collection, op PushOp) (string, string, error) {
	r := l.r
	unlock := r.lock(c.Connector)
	defer unlock()
	rec, err := r.load(c.Connector)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", calstore.ErrRemoteUnavailable, err)
	}
	perms := permissionsOf(rec)
	perm := perms.Calendar
	if c.Kind == "addressbook" {
		perm = perms.Contacts
	}
	if perm != "write" {
		return "", "", calstore.ErrReadOnly
	}
	conn, p, err := r.openConn(rec)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", calstore.ErrRemoteUnavailable, err)
	}
	defer r.keepTokens(rec, conn)
	id, version, err := p.Push(ctx, conn, Remote{ID: c.Remote, Kind: c.Kind}, op)
	switch {
	case err == nil:
		return id, version, nil
	case errors.Is(err, ErrPreconditionRemote):
		return "", "", calstore.ErrPrecondition
	case errors.Is(err, ErrRevoked):
		r.fail(rec, err)
	}
	return "", "", fmt.Errorf("%w: %s did not answer", calstore.ErrRemoteUnavailable, displayName(rec))
}
