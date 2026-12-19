// @file propfind.go
// @description PROPFIND on every resource of the tree: root, principals, homes, collections and objects.
// Used by: server.go.
//
// A missing Depth is read as 1 and `infinity` is refused with D:propfind-finite-depth. Another person's
// principal, home or collection answers 404 like a missing one.
package dav

import (
	"fmt"
	"net/http"
	"strings"

	"harbour/internal/dav/davxml"
)

func (q *rq) depth() (int, bool) {
	switch strings.ToLower(strings.TrimSpace(q.r.Header.Get("Depth"))) {
	case "", "1":
		return 1, true
	case "0":
		return 0, true
	case "infinity":
		q.precondition(http.StatusForbidden, davxml.El(davxml.D("propfind-finite-depth")))
		return 0, false
	}
	q.fail(http.StatusBadRequest, "Depth must be 0, 1 or infinity")
	return 0, false
}

// parsePropfind reads the body of a PROPFIND. An empty body asks for allprop.
func parsePropfind(body *davxml.Elem) (propRequest, error) {
	if body == nil {
		return propRequest{all: true}, nil
	}
	if body.Name != davxml.D("propfind") {
		return propRequest{}, fmt.Errorf("expected D:propfind")
	}
	switch {
	case body.Child(davxml.D("prop")) != nil:
		return parsePropList(body.Child(davxml.D("prop"))), nil
	case body.Child(davxml.D("propname")) != nil:
		return propRequest{names: true}, nil
	default:
		return propRequest{all: true}, nil
	}
}

func (q *rq) propfind() {
	depth, ok := q.depth()
	if !ok {
		return
	}
	body, ok := q.readXML(true)
	if !ok {
		return
	}
	req, err := parsePropfind(body)
	if err != nil {
		q.fail(http.StatusBadRequest, err.Error())
		return
	}
	t := q.t
	var rs []davxml.Response
	switch t.Kind {
	case KindRoot:
		rs = append(rs, q.rootProps().respond(rootHref, req))
	case KindPrincipals:
		rs = append(rs, q.principalsProps().respond(principalsHref, req))
	case KindPrincipal:
		if t.User != q.v.User {
			q.fail(http.StatusNotFound, "not found")
			return
		}
		rs = append(rs, q.principalProps().respond(principalHref(t.User), req))
	case KindHome:
		if t.User != q.v.User {
			q.fail(http.StatusNotFound, "not found")
			return
		}
		rs = append(rs, q.homeProps(t.Home).respond(homeHref(t.Home, t.User), req))
		if depth == 1 {
			vs, err := q.views(kindOfHome(t.Home))
			if err != nil {
				q.fail(http.StatusInternalServerError, fmt.Sprintf("list collections: %v", err))
				return
			}
			for _, cv := range vs {
				rs = append(rs, q.collProps(cv).respond(collHref(t.Home, t.User, cv.seg), req))
			}
		}
	case KindCollection:
		cv, ok := q.resolveCollection()
		if !ok {
			return
		}
		rs = append(rs, q.collProps(cv).respond(collHref(t.Home, t.User, t.Seg), req))
		if depth == 1 {
			objs, err := q.objectsOf(cv, req.cardVersion(), req.wantsData())
			if err != nil {
				q.fail(http.StatusInternalServerError, fmt.Sprintf("list objects: %v", err))
				return
			}
			for _, ov := range objs {
				rs = append(rs, q.objProps(cv, ov, nil).respond(objHref(t.Home, t.User, t.Seg, ov.Name), req))
			}
		}
	case KindObject:
		cv, ok := q.resolveCollection()
		if !ok {
			return
		}
		ov, ok, err := q.objectOf(cv, t.Name, req.cardVersion(), req.wantsData())
		if err != nil {
			q.fail(http.StatusInternalServerError, fmt.Sprintf("read object: %v", err))
			return
		}
		if !ok {
			q.fail(http.StatusNotFound, "not found")
			return
		}
		rs = append(rs, q.objProps(cv, ov, nil).respond(objHref(t.Home, t.User, t.Seg, ov.Name), req))
	default:
		q.fail(http.StatusNotFound, "not found")
		return
	}
	q.multistatus(rs, "")
}
