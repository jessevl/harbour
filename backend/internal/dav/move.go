// @file move.go
// @description MOVE of an object to another collection of the same home, and MKCALENDAR / extended MKCOL in the calendar home.
// Used by: server.go.
//
// MOVE is a delete of the source and a put of the same bytes at the destination, in one transaction (`calstore.Move`):
// the source keeps a tombstone and the destination is a new object with the same UID. MKCALENDAR makes a local VEVENT
// calendar of the viewer's own; the colour a phone sends is kept for that viewer only, like every colour it sets.
package dav

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"harbour/internal/calstore"
	"harbour/internal/dav/davxml"
)

var slugRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

// reservedSlugs are the names of the family space; a person's own calendar may not take them.
var reservedSlugs = map[string]bool{"family": true, "meals": true, "birthdays": true, "family-book": true, "care": true, "work": true, "public-holidays": true}

func (q *rq) move() {
	t := q.t
	if t.Kind != KindObject {
		q.notAllowed()
		return
	}
	src, ok := q.resolveCollection()
	if !ok {
		return
	}
	dest := q.r.Header.Get("Destination")
	du, err := url.Parse(dest)
	if err != nil || dest == "" {
		q.fail(http.StatusBadRequest, "Destination is missing or malformed")
		return
	}
	dt := parseTarget(du.EscapedPath())
	if dt.Kind != KindObject || dt.Home != t.Home || dt.User != t.User {
		q.fail(http.StatusForbidden, "the destination must be an object in the same home")
		return
	}
	dst, ok, err := q.collection(dt)
	if err != nil {
		q.fail(http.StatusInternalServerError, fmt.Sprintf("move: %v", err))
		return
	}
	if !ok {
		q.fail(http.StatusConflict, "the destination collection does not exist")
		return
	}
	if !validName(dt.Name) {
		q.fail(http.StatusForbidden, "bad object name")
		return
	}
	if !q.canWrite(src) || !q.canWrite(dst) {
		q.needPrivileges()
		return
	}
	if src.Collection.Component != dst.Collection.Component {
		q.fail(http.StatusForbidden, "the destination holds other components")
		return
	}
	if src.Collection.ID == dst.Collection.ID && t.Name == dt.Name {
		q.fail(http.StatusForbidden, "the source and the destination are the same")
		return
	}
	existed := false
	if o, err := q.s.store.Object(q.ctx, dst.Collection.ID, dt.Name); err == nil && o != nil {
		existed = true
	} else if err != nil && !errors.Is(err, calstore.ErrNotFound) {
		q.fail(http.StatusInternalServerError, fmt.Sprintf("move: %v", err))
		return
	}
	overwrite := !strings.EqualFold(strings.TrimSpace(q.r.Header.Get("Overwrite")), "F")
	if _, err := q.s.store.Move(q.ctx, src.Collection.ID, t.Name, dst.Collection.ID, dt.Name, q.r.Header.Get("If-Match"), overwrite); err != nil {
		q.storeError(err, dst)
		return
	}
	if existed {
		q.w.WriteHeader(http.StatusNoContent)
		return
	}
	q.w.Header().Set("Location", objHref(dt.Home, dt.User, dst.seg, dt.Name))
	q.w.WriteHeader(http.StatusCreated)
}

// mkcalendar handles MKCALENDAR and the extended MKCOL that asks for a calendar.
func (q *rq) mkcalendar() {
	t := q.t
	if t.Kind != KindCollection || t.User != q.v.User {
		if t.Kind == KindCollection {
			q.fail(http.StatusNotFound, "not found")
			return
		}
		q.notAllowed()
		return
	}
	if t.Home != homeCal {
		// The two address books are fixed.
		q.precondition(http.StatusForbidden, davxml.El(davxml.CR("supported-address-data")))
		return
	}
	body, ok := q.readXML(q.r.Method == "MKCALENDAR")
	if !ok {
		return
	}
	var prop *davxml.Elem
	if body != nil {
		switch {
		case q.r.Method == "MKCALENDAR" && body.Name != davxml.C("mkcalendar"):
			q.fail(http.StatusBadRequest, "expected C:mkcalendar")
			return
		case q.r.Method == "MKCOL" && body.Name != davxml.D("mkcol"):
			q.fail(http.StatusBadRequest, "expected D:mkcol")
			return
		}
		if set := body.Child(davxml.D("set")); set != nil {
			prop = set.Child(davxml.D("prop"))
		}
	}
	if q.r.Method == "MKCOL" {
		rt := prop.Child(dResType)
		if rt == nil || rt.Child(davxml.C("calendar")) == nil {
			if rt != nil && rt.Child(davxml.CR("addressbook")) != nil {
				q.precondition(http.StatusForbidden, davxml.El(davxml.CR("supported-address-data")))
				return
			}
			q.fail(http.StatusForbidden, "only calendars can be made")
			return
		}
	}
	if _, exists, err := q.collection(t); err != nil {
		q.fail(http.StatusInternalServerError, fmt.Sprintf("mkcalendar: %v", err))
		return
	} else if exists {
		q.w.Header().Set("Allow", allowFor(Target{Kind: KindCollection, Home: t.Home}))
		q.fail(http.StatusMethodNotAllowed, "the calendar exists")
		return
	}
	if !slugRe.MatchString(t.Seg) || reservedSlugs[t.Seg] {
		q.precondition(http.StatusForbidden, davxml.El(davxml.C("calendar-collection-location-ok")))
		return
	}
	name, desc, color := t.Seg, "", ""
	if prop != nil {
		if e := prop.Child(dName); e != nil && e.Content() != "" {
			name = e.Content()
		}
		desc = prop.Child(cCalDesc).Content()
		color = prop.Child(cCalColor).Content()
		if set := prop.Child(davxml.C("supported-calendar-component-set")); set != nil {
			hasEvent := false
			for _, comp := range set.Children(davxml.C("comp")) {
				if strings.EqualFold(comp.Attr("name"), "VEVENT") {
					hasEvent = true
				}
			}
			if !hasEvent {
				q.precondition(http.StatusForbidden, davxml.El(davxml.C("supported-calendar-component")))
				return
			}
		}
	}
	c, err := q.s.store.CreateCollection(q.ctx, calstore.Collection{
		Owner: q.v.User, Kind: "calendar", Component: "VEVENT", Slug: t.Seg, Name: name, Hue: q.user.GetString("hue"),
		Description: desc, Source: "local", Order: 20,
	})
	if err != nil {
		var inv *calstore.InvalidError
		if errors.As(err, &inv) {
			q.precondition(http.StatusForbidden, davxml.El(davxml.C("calendar-collection-location-ok")))
			return
		}
		if errors.Is(err, calstore.ErrExists) {
			q.fail(http.StatusMethodNotAllowed, "the calendar exists")
			return
		}
		q.storeError(err, nil)
		return
	}
	if color != "" {
		cv := &collView{View: View{Collection: *c, Level: Everything}, seg: t.Seg}
		p := q.prefsOf(cv)
		p.m[cCalColor] = davxml.Txt(cCalColor, color)
		if err := q.savePrefs(cv, p); err != nil {
			q.fail(http.StatusInternalServerError, fmt.Sprintf("mkcalendar: save colour: %v", err))
			return
		}
	}
	q.w.Header().Set("Location", collHref(t.Home, t.User, t.Seg))
	q.w.WriteHeader(http.StatusCreated)
}
