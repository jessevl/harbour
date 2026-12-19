// @file query_card.go
// @description REPORT addressbook-query: prop-filter with text-match, is-not-defined and param-filter, anyof and allof, limit, and address-data in the negotiated vCard version.
// Used by: report.go.
//
// Cards are read whole and filtered in memory: an address book holds hundreds of cards, not millions. A search that is
// cut by `nresults` answers like a truncated sync page, with a 507 response for the collection (RFC 6352 §8.6.1).
package dav

import (
	"fmt"
	"net/http"
	"strconv"

	"harbour/internal/contentline"
	"harbour/internal/dav/davxml"
)

func (q *rq) addressbookQuery(cv *collView, body *davxml.Elem) {
	req := propRequest{}
	if p := body.Child(davxml.D("prop")); p != nil {
		req = parsePropList(p)
	}
	var filters []propFilter
	allOf := false
	if f := body.Child(davxml.CR("filter")); f != nil {
		allOf = f.Attr("test") == "allof"
		for _, p := range f.Children(davxml.CR("prop-filter")) {
			pf, ok := parsePropFilter(p, true)
			if !ok {
				q.fail(http.StatusBadRequest, "malformed filter")
				return
			}
			filters = append(filters, pf)
		}
	}
	limit := 0
	if n, err := strconv.Atoi(body.Child(davxml.CR("limit")).Child(davxml.CR("nresults")).Content()); err == nil && n > 0 {
		limit = n
	}
	objs, err := q.objectsOf(cv, req.cardVersion(), true)
	if err != nil {
		q.fail(http.StatusInternalServerError, fmt.Sprintf("query: %v", err))
		return
	}
	t := q.t
	var rs []davxml.Response
	truncated := false
	mc := &matchCtx{}
	for _, ov := range objs {
		if len(filters) > 0 {
			root, err := contentline.Parse(ov.Data)
			if err != nil {
				continue
			}
			if !matchCard(mc, root, filters, allOf) {
				continue
			}
		}
		if limit > 0 && len(rs) >= limit {
			truncated = true
			break
		}
		rs = append(rs, q.objProps(cv, ov, nil).respond(objHref(t.Home, t.User, t.Seg, ov.Name), req))
	}
	if truncated {
		rs = append(rs, davxml.Response{Href: collHref(t.Home, t.User, t.Seg), Status: http.StatusInsufficientStorage})
	}
	q.multistatus(rs, "")
}

// matchCard combines the prop-filters of a card filter: any of them by default, all of them with test="allof".
func matchCard(mc *matchCtx, card *contentline.Component, filters []propFilter, allOf bool) bool {
	for _, pf := range filters {
		ok := pf.matchLines(mc, card)
		if allOf && !ok {
			return false
		}
		if !allOf && ok {
			return true
		}
	}
	return allOf
}
