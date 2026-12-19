// @file live.go
// @description Live-only connector calendars in the range: their objects come from the in-memory mirror (calstore.Computed of kind "connector") and pass through the same levels and redaction as stored ones; a provider that did not answer is reported as reachable:false.
// Used by: instances.go (loadWindow), range.go (the version and the collections of an answer).
//
// A live-only event has no row, so its id is "live:<collection>:<href>"; it can be read in the window and written over
// DAV or by creating events, but not opened or patched by id (the write goes to the provider through calstore.Remote).
package calendar

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"harbour/internal/calstore"
)

// reachabler is implemented by the live-only provider: false when the provider did not answer the last check.
type reachabler interface {
	Reachable(collection string) bool
}

// liveObjects returns the mirror's objects of a live-only collection that overlap [from, to).
func (s *Service) liveObjects(ctx context.Context, userID string, c *calstore.Collection, from, to time.Time) ([]calstore.Object, error) {
	p, ok := s.store.ComputedFor(c.Computed)
	if !ok {
		return nil, nil
	}
	list, err := p.List(ctx, userID, c)
	if err != nil {
		return nil, err
	}
	var out []calstore.Object
	for _, o := range list {
		ix := o.Index
		if !ix.RangeStart.IsZero() && !ix.RangeStart.Before(to) {
			continue
		}
		if !ix.RangeEnd.IsZero() && !ix.RangeEnd.After(from) {
			continue
		}
		out = append(out, calstore.Object{ID: "live:" + c.ID + ":" + o.Href, Collection: c.ID, Href: o.Href, UID: o.UID, Component: c.Component, ETag: o.ETag, Data: o.Data, Index: ix})
	}
	return out, nil
}

// liveVersion is the part of a range version that a live-only collection adds: what its mirror holds.
func (s *Service) liveVersion(ctx context.Context, userID string, c *calstore.Collection) string {
	p, ok := s.store.ComputedFor(c.Computed)
	if !ok {
		return ""
	}
	v, err := p.Version(ctx, userID, c)
	if err != nil {
		return "err"
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(v)))[:16]
}

// reachable says whether a live-only collection's provider answered the last time. Other collections are always reachable.
func (s *Service) reachable(c *calstore.Collection) *bool {
	if c.Computed != calstore.RemoteKind {
		return nil
	}
	p, ok := s.store.ComputedFor(c.Computed)
	r, isR := p.(reachabler)
	v := ok && isR && r.Reachable(c.ID)
	return &v
}
