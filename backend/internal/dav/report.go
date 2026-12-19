// @file report.go
// @description REPORT dispatch: which report may run on which resource, and the two principal reports that Harbour answers empty.
// Used by: server.go.
//
// Any report not listed in dav.md answers 403 with D:supported-report. The reports on principals exist because iOS asks
// for them: `expand-property` answers each property as 404 (there is no delegation) and the principal searches are empty.
package dav

import (
	"net/http"

	"harbour/internal/dav/davxml"
)

func (q *rq) unsupportedReport() {
	q.precondition(http.StatusForbidden, davxml.El(davxml.D("supported-report")))
}

func (q *rq) report() {
	t := q.t
	body, ok := q.readXML(false)
	if !ok {
		return
	}
	switch t.Kind {
	case KindPrincipal, KindPrincipals:
		if t.Kind == KindPrincipal && t.User != q.v.User {
			q.fail(http.StatusNotFound, "not found")
			return
		}
		q.principalReport(body)
	case KindCollection:
		cv, ok := q.resolveCollection()
		if !ok {
			return
		}
		card := cv.isCard()
		switch body.Name {
		case davxml.D("sync-collection"):
			q.syncCollection(cv, body)
		case davxml.C("calendar-query"):
			if card {
				q.unsupportedReport()
				return
			}
			q.calendarQuery(cv, body)
		case davxml.C("calendar-multiget"):
			if card {
				q.unsupportedReport()
				return
			}
			q.multiget(cv, body)
		case davxml.C("free-busy-query"):
			if card {
				q.unsupportedReport()
				return
			}
			q.freeBusy(cv, body)
		case davxml.CR("addressbook-query"):
			if !card {
				q.unsupportedReport()
				return
			}
			q.addressbookQuery(cv, body)
		case davxml.CR("addressbook-multiget"):
			if !card {
				q.unsupportedReport()
				return
			}
			q.multiget(cv, body)
		default:
			q.unsupportedReport()
		}
	default:
		q.unsupportedReport()
	}
}

// principalReport answers the reports iOS sends to principals.
func (q *rq) principalReport(body *davxml.Elem) {
	switch body.Name {
	case davxml.D("expand-property"):
		// Each requested property is 404: there are no proxies or delegates to expand.
		var props []*davxml.Elem
		for _, p := range body.Children(davxml.D("property")) {
			props = append(props, davxml.El(davxml.Name{Space: propNamespace(p), Local: p.Attr("name")}))
		}
		href := principalHref(q.v.User)
		if q.t.Kind == KindPrincipals {
			href = principalsHref
		}
		r := davxml.Response{Href: href}
		if len(props) > 0 {
			r.Propstats = []davxml.Propstat{{Status: http.StatusNotFound, Props: props}}
		} else {
			r.Status = http.StatusOK
		}
		q.multistatus([]davxml.Response{r}, "")
	case davxml.D("principal-property-search"):
		q.multistatus(nil, "")
	case davxml.D("principal-search-property-set"):
		q.writeXML(http.StatusOK, davxml.Document(davxml.El(davxml.D("principal-search-property-set"))))
	default:
		q.unsupportedReport()
	}
}

// propNamespace is the namespace of a D:property in expand-property; DAV: when it names none.
func propNamespace(p *davxml.Elem) string {
	if ns := p.Attr("namespace"); ns != "" {
		return ns
	}
	return davxml.NSDAV
}
