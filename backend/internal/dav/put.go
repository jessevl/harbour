// @file put.go
// @description GET, HEAD, PUT and DELETE of objects, DELETE of a calendar, and the mapping of store errors to DAV answers.
// Used by: server.go.
//
// PUT follows dav.md, Writes: checks before parsing (privilege, size, media type), conditions, then `calstore.Put` with
// Via "dav" (the sticky X-HARBOUR-* rule and the term rewriter live there). The ETag is left out of the answer whenever
// the stored bytes differ from the sent ones, so the client fetches the object again (RFC 4791 §5.3.4).
package dav

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"harbour/internal/calstore"
	"harbour/internal/dav/davxml"
)

// preFor builds the precondition element in the namespace of the home.
func (q *rq) preFor(local string) *davxml.Elem { return preElem(q.t.Home, local) }

func (q *rq) needPrivileges() {
	q.precondition(http.StatusForbidden, davxml.El(davxml.D("need-privileges")))
}

// storeError answers a failed store call.
func (q *rq) storeError(err error, cv *collView) {
	var inv *calstore.InvalidError
	var conflict *calstore.UIDConflictError
	card := cv != nil && cv.isCard()
	switch {
	case errors.Is(err, calstore.ErrPrecondition):
		q.fail(http.StatusPreconditionFailed, "precondition failed")
	case errors.Is(err, calstore.ErrNotFound):
		q.fail(http.StatusNotFound, "not found")
	case errors.Is(err, calstore.ErrReadOnly):
		q.needPrivileges()
	case errors.Is(err, calstore.ErrRemoteUnavailable): // a live-only calendar whose provider did not take the write (connectors.md)
		q.fail(http.StatusServiceUnavailable, "the provider did not answer; nothing was changed")
	case errors.As(err, &conflict):
		el := q.preFor("no-uid-conflict")
		if cv != nil {
			el.Kids = append(el.Kids, davxml.Href(objHref(q.t.Home, q.t.User, cv.seg, conflict.Href)))
		}
		q.precondition(http.StatusForbidden, el)
	case errors.As(err, &inv):
		pre := inv.Precondition
		if card {
			switch pre {
			case "valid-calendar-object-resource":
				pre = "valid-address-data"
			case "supported-calendar-component":
				pre = "supported-address-data"
			}
		}
		switch pre {
		case "valid-calendar-data", "valid-address-data", "valid-calendar-object-resource", "supported-calendar-component",
			"supported-calendar-data", "supported-address-data", "max-resource-size", "no-uid-conflict":
			q.precondition(http.StatusForbidden, q.preFor(pre))
		default:
			q.fail(http.StatusForbidden, inv.Message)
		}
	default:
		q.fail(http.StatusInternalServerError, fmt.Sprintf("%s %s: %v", q.r.Method, q.r.URL.Path, err))
	}
}

func (q *rq) get() {
	t := q.t
	if t.Kind != KindObject {
		q.notAllowed()
		return
	}
	cv, ok := q.resolveCollection()
	if !ok {
		return
	}
	ver := ""
	if cv.isCard() {
		ver = acceptVersion(q.r.Header.Get("Accept"))
	}
	ov, ok, err := q.objectOf(cv, t.Name, ver, true)
	if err != nil {
		q.fail(http.StatusInternalServerError, fmt.Sprintf("get: %v", err))
		return
	}
	if !ok {
		q.fail(http.StatusNotFound, "not found")
		return
	}
	h := q.w.Header()
	h.Set("ETag", ov.ETag)
	if !ov.Modified.IsZero() {
		h.Set("Last-Modified", ov.Modified.UTC().Format(http.TimeFormat))
	}
	h.Set("Content-Type", cv.contentType())
	if inm := q.r.Header.Get("If-None-Match"); inm != "" && (inm == "*" || etagIn(inm, ov.ETag)) {
		q.w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Length", strconv.Itoa(len(ov.Data)))
	q.w.WriteHeader(http.StatusOK)
	if q.r.Method != http.MethodHead {
		_, _ = q.w.Write(ov.Data)
	}
}

// etagIn compares an If-None-Match list with an ETag, weakly.
func etagIn(header, etag string) bool {
	for _, p := range strings.Split(header, ",") {
		if strings.TrimPrefix(strings.TrimSpace(p), "W/") == etag {
			return true
		}
	}
	return false
}

func (q *rq) put() {
	t := q.t
	if t.Kind != KindObject {
		q.notAllowed()
		return
	}
	cv, ok := q.resolveCollection()
	if !ok {
		return
	}
	if !q.canWrite(cv) {
		q.needPrivileges()
		return
	}
	card := cv.isCard()
	if !validName(t.Name) {
		q.fail(http.StatusForbidden, "bad object name")
		return
	}
	if ct := q.r.Header.Get("Content-Type"); ct != "" {
		mt, _, err := mime.ParseMediaType(ct)
		okType := mt == "text/calendar"
		pre := "supported-calendar-data"
		if card {
			okType = mt == "text/vcard" || mt == "text/x-vcard"
			pre = "supported-address-data"
		}
		if err != nil || !okType {
			q.precondition(http.StatusForbidden, q.preFor(pre))
			return
		}
	}
	if q.r.ContentLength > calstore.MaxObjectSize {
		q.precondition(http.StatusForbidden, q.preFor("max-resource-size"))
		return
	}
	body, err := readAtMost(q.r, calstore.MaxObjectSize)
	if err != nil {
		if errors.Is(err, errTooLarge) {
			q.precondition(http.StatusForbidden, q.preFor("max-resource-size"))
		} else {
			q.fail(http.StatusBadRequest, "could not read the request body")
		}
		return
	}
	q.s.capture(q.r.URL.Path, body)
	res, err := q.s.store.Put(q.ctx, cv.Collection.ID, t.Name, body, calstore.PutOptions{
		IfMatch: q.r.Header.Get("If-Match"), IfNoneMatch: q.r.Header.Get("If-None-Match"), Via: "dav", Actor: q.v.User,
	})
	if err != nil {
		q.storeError(err, cv)
		return
	}
	h := q.w.Header()
	if !res.Rewritten && res.Object != nil {
		h.Set("ETag", res.Object.ETag)
	}
	if res.Created {
		q.w.WriteHeader(http.StatusCreated)
		return
	}
	q.w.WriteHeader(http.StatusNoContent)
}

func (q *rq) delete() {
	t := q.t
	switch t.Kind {
	case KindObject:
		cv, ok := q.resolveCollection()
		if !ok {
			return
		}
		if !q.canWrite(cv) {
			q.needPrivileges()
			return
		}
		// A person's delete from a phone: an event is kept in Recently deleted (calstore/deleted.go).
		if err := q.s.store.DeleteKeeping(q.ctx, cv.Collection.ID, t.Name, q.r.Header.Get("If-Match"), calstore.Deleter{Person: q.v.User, Via: "dav"}); err != nil {
			q.storeError(err, cv)
			return
		}
		q.w.WriteHeader(http.StatusNoContent)
	case KindCollection:
		cv, ok := q.resolveCollection()
		if !ok {
			return
		}
		c := cv.Collection
		// Only the viewer's own further calendars can be deleted; personal, shared and computed ones cannot.
		if c.Owner != q.v.User || c.Kind != "calendar" || c.Source != "local" || c.Slug == "personal" {
			q.needPrivileges()
			return
		}
		if err := q.s.store.DeleteCollection(q.ctx, c.ID); err != nil {
			q.storeError(err, cv)
			return
		}
		q.w.WriteHeader(http.StatusNoContent)
	default:
		q.notAllowed()
	}
}
