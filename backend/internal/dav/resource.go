// @file resource.go
// @description Resolving a path to a collection the viewer may see, the books scope, and presenting objects as the viewer sees them (levels, redaction, ETags, vCard versions, computed collections).
// Used by: every handler that reads or writes a collection.
//
// "Not visible" and "not there" are the same answer (404), so ids cannot be probed (dav.md, Addresses). A collection is
// found by listing the views visibility gives the viewer and matching the name in the home, never by loading the id the
// path names.
package dav

import (
	"context"
	"sort"
	"strings"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/calstore/vcard"
	"harbour/internal/contentline"
)

// collView is a collection as the viewer sees it, with its name in the home.
type collView struct {
	View
	seg      string
	computed calstore.Computed
	prefs    *prefs
}

func (cv *collView) isCard() bool { return cv.Collection.Component == "VCARD" }

func (s *Server) bg() context.Context { return context.Background() }

// homeName is the segment of a collection in the viewer's home.
func homeName(c *calstore.Collection, viewer string) string {
	if c.Owner == "" || c.Owner == viewer {
		return c.Slug
	}
	return "_" + c.Owner + "_" + c.Slug
}

// views lists the collections of a kind the viewer may see, in the order of the home: with the books scope applied,
// and the Family book first.
func (q *rq) views(kind string) ([]*collView, error) {
	if vs, ok := q.viewCache[kind]; ok {
		return vs, nil
	}
	list, err := q.s.vis.Collections(q.ctx, q.v, kind)
	if err != nil {
		return nil, err
	}
	out := make([]*collView, 0, len(list))
	for _, v := range list {
		if v.Level == Hidden {
			continue
		}
		c := v.Collection
		if kind == "addressbook" {
			switch q.cred.Books {
			case "family":
				if c.Owner != "" {
					continue
				}
			case "mine":
				if c.Owner != q.v.User {
					continue
				}
			}
		}
		cv := &collView{View: v, seg: homeName(&c, q.v.User)}
		if c.Source == "computed" {
			if p, ok := q.s.store.ComputedFor(c.Computed); ok {
				cv.computed = p
			}
		}
		out = append(out, cv)
	}
	if kind == "addressbook" {
		sort.SliceStable(out, func(i, j int) bool { return out[i].Collection.Owner == "" && out[j].Collection.Owner != "" })
	}
	q.viewCache[kind] = out
	return out, nil
}

// collection resolves the collection a target names. ok is false for an unknown or invisible one.
func (q *rq) collection(t Target) (*collView, bool, error) {
	if t.User != q.v.User {
		return nil, false, nil
	}
	vs, err := q.views(kindOfHome(t.Home))
	if err != nil {
		return nil, false, err
	}
	for _, cv := range vs {
		if cv.seg == t.Seg {
			return cv, true, nil
		}
	}
	return nil, false, nil
}

// canWrite reports whether the viewer may write to the collection.
func (q *rq) canWrite(cv *collView) bool {
	c := cv.Collection
	if c.ReadOnly() || cv.ReadOnly {
		return false
	}
	return q.s.vis.CanWrite(q.ctx, q.v, &c)
}

// ownerName is the display name of a user, cached for the request.
func (q *rq) ownerName(id string) string {
	if n, ok := q.names[id]; ok {
		return n
	}
	name := ""
	if rec, err := q.s.app.FindRecordById("users", id); err == nil {
		name = rec.GetString("name")
	}
	q.names[id] = name
	return name
}

// displayName is the name a collection has in the viewer's home before the viewer's own PROPPATCH.
func (q *rq) displayName(cv *collView) string {
	c := cv.Collection
	if c.Owner == "" || c.Owner == q.v.User {
		return c.Name
	}
	return q.ownerName(c.Owner) + " · " + c.Name
}

// ownerHref is the principal that owns a collection (the viewer for the family space).
func (q *rq) ownerHref(cv *collView) string {
	if o := cv.Collection.Owner; o != "" {
		return principalHref(o)
	}
	return principalHref(q.v.User)
}

// householdZone is the household's time zone (UTC when unset).
func (q *rq) householdZone() *time.Location {
	var tz string
	if err := q.s.app.DB().NewQuery("SELECT timeZone FROM household LIMIT 1").Row(&tz); err == nil && tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			return l
		}
	}
	return time.UTC
}

// objView is an object as the viewer sees it.
type objView struct {
	Name     string
	ETag     string
	Data     []byte // the bytes served; nil when they were not asked for
	Length   int
	Modseq   int64
	Modified time.Time
	Level    Level
	Obj      *calstore.Object
}

const (
	ctypeEvent = "text/calendar; charset=utf-8; component=VEVENT"
	ctypeCard  = "text/vcard; charset=utf-8"
)

func (cv *collView) contentType() string {
	if cv.isCard() {
		return ctypeCard
	}
	return "text/calendar; charset=utf-8; component=" + cv.Collection.Component
}

// present shows a stored object to the viewer. ok is false when the viewer may not see it. With needData the served
// bytes are filled in (the object must carry its text). ver is the vCard version asked for.
func (q *rq) present(cv *collView, o *calstore.Object, ver string, needData bool) (objView, bool) {
	ov := objView{Name: o.Href, ETag: o.ETag, Modseq: o.Modseq, Modified: o.Updated, Level: Everything, Obj: o}
	c := cv.Collection
	if cv.isCard() {
		if needData {
			ov.Data = serveCard(o.Data, o.Index.Version, ver)
			ov.Length = len(ov.Data)
		}
		return ov, true
	}
	lvl := q.s.vis.ObjectLevel(q.v, &c, cv.Level, o.Index)
	if lvl == Hidden {
		return ov, false
	}
	ov.Level = lvl
	if lvl == Everything {
		if needData {
			ov.Data, ov.Length = o.Data, len(o.Data)
		}
		return ov, true
	}
	ov.ETag = q.s.vis.RedactedETag(o.ETag, lvl)
	if needData {
		root, err := contentline.Parse(o.Data)
		if err != nil {
			return ov, false
		}
		red := q.s.vis.Redact(root, lvl, &c, q.v)
		if red == nil {
			return ov, false
		}
		ov.Data = red.Bytes()
		ov.Length = len(ov.Data)
	}
	return ov, true
}

// serveCard converts a stored card to the version asked for. An unparsable card is served as it is.
func serveCard(data []byte, have, want string) []byte {
	if want == "" || have == want {
		return data
	}
	root, err := contentline.Parse(data)
	if err != nil {
		return data
	}
	return vcard.Convert(root, want).Bytes()
}

// visibleTree parses an event as the viewer sees it. ok is false when the viewer sees nothing of it.
func (q *rq) visibleTree(cv *collView, o *calstore.Object) (*contentline.Component, Level, bool) {
	c := cv.Collection
	lvl := q.s.vis.ObjectLevel(q.v, &c, cv.Level, o.Index)
	if lvl == Hidden {
		return nil, lvl, false
	}
	root, err := contentline.Parse(o.Data)
	if err != nil {
		return nil, lvl, false
	}
	if lvl == Everything {
		return root, lvl, true
	}
	red := q.s.vis.Redact(root, lvl, &c, q.v)
	if red == nil {
		return nil, lvl, false
	}
	return red, lvl, true
}

// computedSet is one built list with its names indexed.
type computedSet struct {
	list   []objView
	byName map[string]int
}

// computedObjects lists a computed collection's objects, as presented. A collection whose provider is not registered
// is empty. The list is built once per request.
func (q *rq) computedObjects(cv *collView) ([]objView, error) {
	set, err := q.computedSetOf(cv)
	if set == nil {
		return nil, err
	}
	return set.list, nil
}

// computedSetOf builds the collection's list on first use in this request and keeps it.
func (q *rq) computedSetOf(cv *collView) (*computedSet, error) {
	if cv.computed == nil {
		return nil, nil
	}
	if set, ok := q.computed[cv.Collection.ID]; ok {
		return set, nil
	}
	c := cv.Collection
	list, err := cv.computed.List(q.ctx, q.v.User, &c)
	if err != nil {
		return nil, err
	}
	out := make([]objView, 0, len(list))
	for _, co := range list {
		out = append(out, objView{Name: co.Href, ETag: co.ETag, Data: co.Data, Length: len(co.Data), Level: Everything,
			Obj: &calstore.Object{Href: co.Href, UID: co.UID, ETag: co.ETag, Data: co.Data, Index: co.Index, Component: c.Component}})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	set := &computedSet{list: out, byName: make(map[string]int, len(out))}
	for i := range out {
		set.byName[out[i].Name] = i
	}
	if q.computed == nil {
		q.computed = map[string]*computedSet{}
	}
	q.computed[cv.Collection.ID] = set
	return set, nil
}

// objectsOf lists the objects of a collection as presented, ordered by name. needData fills in the served bytes.
func (q *rq) objectsOf(cv *collView, ver string, needData bool) ([]objView, error) {
	if cv.Collection.Source == "computed" {
		return q.computedObjects(cv)
	}
	objs, err := q.s.store.List(q.ctx, cv.Collection.ID, needData)
	if err != nil {
		return nil, err
	}
	out := make([]objView, 0, len(objs))
	for i := range objs {
		if ov, ok := q.present(cv, &objs[i], ver, needData); ok {
			out = append(out, ov)
		}
	}
	return out, nil
}

// objectOf finds one object by name as presented. ok is false when it is not there or not visible.
func (q *rq) objectOf(cv *collView, name, ver string, needData bool) (objView, bool, error) {
	if cv.Collection.Source == "computed" {
		set, err := q.computedSetOf(cv)
		if set == nil {
			return objView{}, false, err
		}
		if i, ok := set.byName[name]; ok {
			return set.list[i], true, nil
		}
		return objView{}, false, nil
	}
	o, err := q.s.store.Object(q.ctx, cv.Collection.ID, name)
	if err != nil {
		if isNotFound(err) {
			return objView{}, false, nil
		}
		return objView{}, false, err
	}
	ov, ok := q.present(cv, o, ver, needData)
	return ov, ok, nil
}

// vcardVersion is the version a request asks for: the Accept header of a GET, or the attributes of address-data.
func acceptVersion(accept string) string {
	for _, part := range strings.Split(accept, ",") {
		p := strings.ReplaceAll(strings.ToLower(part), " ", "")
		if strings.Contains(p, "version=4.0") {
			return "4.0"
		}
	}
	return "3.0"
}
