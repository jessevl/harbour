// @file sync.go
// @description Sync tokens and the sync-collection report (RFC 6578), for local and computed collections.
// Used by: props.go (sync-token, getctag), report.go.
//
// Local token: urn:harbour:sync:<collectionId>:<modseq>.<ruleEpoch>. Computed token: urn:harbour:sync:<collectionId>:c.<version>.
// A token is valid when it names this collection, is not older than the collection's purgedModseq, carries the current
// rule epoch (a visibility change makes every phone refetch under its new level) and does not come from the future.
// Changes come in modseq order; a page that ends before the last change closes with a 507 response for the collection,
// and its token points at the last object sent.
package dav

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"harbour/internal/dav/davxml"
)

const (
	tokenPrefix     = "urn:harbour:sync:"
	defaultPage     = 500
	maxPage         = 1000
	maxMultigetHref = 1000
)

type syncToken struct {
	collection string
	computed   bool
	version    string // computed
	modseq     int64
	epoch      int64
}

func (t syncToken) String() string {
	if t.computed {
		return tokenPrefix + t.collection + ":c." + t.version
	}
	return fmt.Sprintf("%s%s:%d.%d", tokenPrefix, t.collection, t.modseq, t.epoch)
}

func parseSyncToken(s string) (syncToken, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(s), tokenPrefix)
	if !ok {
		return syncToken{}, false
	}
	id, tail, ok := strings.Cut(rest, ":")
	if !ok || id == "" {
		return syncToken{}, false
	}
	if v, ok := strings.CutPrefix(tail, "c."); ok {
		return syncToken{collection: id, computed: true, version: v}, true
	}
	m, e, ok := strings.Cut(tail, ".")
	if !ok {
		return syncToken{}, false
	}
	mod, err1 := strconv.ParseInt(m, 10, 64)
	ep, err2 := strconv.ParseInt(e, 10, 64)
	if err1 != nil || err2 != nil || mod < 0 || ep < 0 {
		return syncToken{}, false
	}
	return syncToken{collection: id, modseq: mod, epoch: ep}, true
}

// currentToken is the token that stands for the collection now.
func (q *rq) currentToken(cv *collView) (syncToken, error) {
	c := cv.Collection
	if c.Source == "computed" {
		v := "0"
		if cv.computed != nil {
			var err error
			if v, err = cv.computed.Version(q.ctx, q.v.User, &c); err != nil {
				return syncToken{}, err
			}
		}
		return syncToken{collection: c.ID, computed: true, version: v}, nil
	}
	return syncToken{collection: c.ID, modseq: c.Modseq, epoch: c.RuleEpoch}, nil
}

func (q *rq) syncToken(cv *collView) (string, error) {
	t, err := q.currentToken(cv)
	return t.String(), err
}

func (q *rq) syncInvalid() {
	q.precondition(http.StatusForbidden, davxml.El(davxml.D("valid-sync-token")))
}

// syncCollection answers a D:sync-collection report.
func (q *rq) syncCollection(cv *collView, body *davxml.Elem) {
	t := q.t
	if lvl := body.Child(davxml.D("sync-level")).Content(); lvl != "" && lvl != "1" {
		if strings.EqualFold(lvl, "infinite") || strings.EqualFold(lvl, "infinity") {
			q.precondition(http.StatusForbidden, davxml.El(davxml.D("sync-traversal-supported")))
		} else {
			q.fail(http.StatusBadRequest, "sync-level must be 1")
		}
		return
	}
	req := propRequest{}
	if p := body.Child(davxml.D("prop")); p != nil {
		req = parsePropList(p)
	}
	page := defaultPage
	if n, err := strconv.Atoi(body.Child(davxml.D("limit")).Child(davxml.D("nresults")).Content()); err == nil && n > 0 {
		page = min(n, maxPage)
	}
	given := body.Child(davxml.D("sync-token")).Content()
	cur, err := q.currentToken(cv)
	if err != nil {
		q.fail(http.StatusInternalServerError, fmt.Sprintf("sync token: %v", err))
		return
	}
	c := cv.Collection
	var rs []davxml.Response

	if c.Source == "computed" {
		if given != "" {
			tok, ok := parseSyncToken(given)
			if !ok || !tok.computed || tok.collection != c.ID || tok.version != cur.version {
				q.syncInvalid()
				return
			}
			// Nothing changed since the client's token.
			q.multistatus(nil, cur.String())
			return
		}
		objs, err := q.objectsOf(cv, req.cardVersion(), req.wantsData())
		if err != nil {
			q.fail(http.StatusInternalServerError, fmt.Sprintf("list computed: %v", err))
			return
		}
		for _, ov := range objs {
			rs = append(rs, q.objProps(cv, ov, nil).respond(objHref(t.Home, t.User, t.Seg, ov.Name), req))
		}
		q.multistatus(rs, cur.String())
		return
	}

	var since int64
	if given != "" {
		tok, ok := parseSyncToken(given)
		if !ok || tok.computed || tok.collection != c.ID || tok.modseq < c.PurgedModseq || tok.epoch != c.RuleEpoch || tok.modseq > c.Modseq {
			q.syncInvalid()
			return
		}
		since = tok.modseq
	}
	objs, last, more, err := q.s.store.Changes(q.ctx, c.ID, since, page)
	if err != nil {
		q.fail(http.StatusInternalServerError, fmt.Sprintf("changes: %v", err))
		return
	}
	incremental := given != ""
	wantData := req.wantsData()
	ver := req.cardVersion()
	for i := range objs {
		o := &objs[i]
		href := objHref(t.Home, t.User, t.Seg, o.Href)
		if o.Deleted {
			if incremental {
				rs = append(rs, davxml.Response{Href: href, Status: http.StatusNotFound})
			}
			continue
		}
		ov, ok := q.present(cv, o, ver, wantData)
		if !ok {
			if incremental {
				rs = append(rs, davxml.Response{Href: href, Status: http.StatusNotFound})
			}
			continue
		}
		rs = append(rs, q.objProps(cv, ov, nil).respond(href, req))
	}
	next := syncToken{collection: c.ID, modseq: max(last, c.Modseq), epoch: c.RuleEpoch}
	if more {
		next.modseq = last
		rs = append(rs, davxml.Response{Href: collHref(t.Home, t.User, t.Seg), Status: http.StatusInsufficientStorage})
	}
	q.multistatus(rs, next.String())
}
