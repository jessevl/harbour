// @file props.go
// @description The property table of dav.md: for each kind of resource, the properties it has and how each is computed, plus the request side (allprop, propname, prop) shared by PROPFIND and the reports.
// Used by: propfind.go, report.go, sync.go, multiget.go, proppatch.go.
//
// A propSet is built per resource and evaluates a property only when it is asked for, so a Depth 1 listing that wants
// getetag never renders an event. Unknown properties answer 404 in their own propstat.
package dav

import (
	"net/http"
	"strconv"

	"harbour/internal/calstore"
	"harbour/internal/dav/davxml"
)

var (
	dName        = davxml.D("displayname")
	dResType     = davxml.D("resourcetype")
	dGetETag     = davxml.D("getetag")
	dGetCType    = davxml.D("getcontenttype")
	dGetLength   = davxml.D("getcontentlength")
	dGetModified = davxml.D("getlastmodified")
	cCalData     = davxml.C("calendar-data")
	crAddrData   = davxml.CR("address-data")
	cCalColor    = davxml.A("calendar-color")
	cCalOrder    = davxml.A("calendar-order")
	cCalDesc     = davxml.C("calendar-description")
	crBookDesc   = davxml.CR("addressbook-description")
)

type propDef struct {
	fn  func(req *davxml.Elem) (*davxml.Elem, error)
	all bool // part of allprop
}

// propSet is the properties of one resource, in the order dav.md lists them.
type propSet struct {
	order []davxml.Name
	m     map[davxml.Name]propDef
}

func newPropSet() *propSet { return &propSet{m: map[davxml.Name]propDef{}} }

// add registers a property whose value is computed when asked for.
func (ps *propSet) add(n davxml.Name, all bool, fn func(req *davxml.Elem) (*davxml.Elem, error)) {
	if _, ok := ps.m[n]; !ok {
		ps.order = append(ps.order, n)
	}
	ps.m[n] = propDef{fn: fn, all: all}
}

// set registers a property with a fixed value.
func (ps *propSet) set(n davxml.Name, e *davxml.Elem) {
	ps.add(n, true, func(*davxml.Elem) (*davxml.Elem, error) { return e, nil })
}

// setText registers a text property.
func (ps *propSet) setText(n davxml.Name, text string) { ps.set(n, davxml.Txt(n, text)) }

// propRequest is the property part of a PROPFIND or a report.
type propRequest struct {
	all, names bool
	list       []*davxml.Elem
}

// parsePropList reads the children of a D:prop.
func parsePropList(prop *davxml.Elem) propRequest {
	return propRequest{list: prop.Kids}
}

// has reports whether the named property is asked for (or allprop is).
func (r propRequest) has(n ...davxml.Name) bool {
	if r.all {
		return true
	}
	for _, e := range r.list {
		for _, x := range n {
			if e.Name == x {
				return true
			}
		}
	}
	return false
}

// wantsData reports whether answering needs the object's text: its length, or the calendar or address data.
func (r propRequest) wantsData() bool {
	return r.all || r.has(dGetLength, cCalData, crAddrData)
}

// cardVersion is the vCard version the request asks for in address-data (3.0 when it does not say).
func (r propRequest) cardVersion() string {
	for _, e := range r.list {
		if e.Name == crAddrData {
			if v := e.Attr("version"); v == "4.0" || v == "3.0" {
				return v
			}
		}
	}
	return "3.0"
}

// find returns the requested element of a name.
func (r propRequest) find(n davxml.Name) *davxml.Elem {
	for _, e := range r.list {
		if e.Name == n {
			return e
		}
	}
	return nil
}

// respond evaluates the request against the set.
func (ps *propSet) respond(href string, req propRequest) davxml.Response {
	var found, missing []*davxml.Elem
	fail := false
	eval := func(n davxml.Name, asked *davxml.Elem) {
		def, ok := ps.m[n]
		if !ok {
			missing = append(missing, davxml.El(n))
			return
		}
		e, err := def.fn(asked)
		if err != nil || e == nil {
			fail = true
			missing = append(missing, davxml.El(n))
			return
		}
		found = append(found, e)
	}
	switch {
	case req.names:
		for _, n := range ps.order {
			found = append(found, davxml.El(n))
		}
	case req.all:
		for _, n := range ps.order {
			if ps.m[n].all {
				eval(n, nil)
			}
		}
	default:
		for _, e := range req.list {
			eval(e.Name, e)
		}
	}
	r := davxml.Response{Href: href}
	if len(found) > 0 {
		r.Propstats = append(r.Propstats, davxml.Propstat{Status: http.StatusOK, Props: found})
	}
	if len(missing) > 0 {
		st := http.StatusNotFound
		if fail {
			st = http.StatusInternalServerError
		}
		r.Propstats = append(r.Propstats, davxml.Propstat{Status: st, Props: missing})
	}
	if len(r.Propstats) == 0 {
		r.Propstats = []davxml.Propstat{{Status: http.StatusOK}}
	}
	return r
}

// ---- builders for the resources ----

func hrefProp(n davxml.Name, href string) *davxml.Elem { return davxml.El(n, davxml.Href(href)) }

func privilege(names ...string) *davxml.Elem {
	set := davxml.El(davxml.D("current-user-privilege-set"))
	for _, n := range names {
		set.Kids = append(set.Kids, davxml.El(davxml.D("privilege"), davxml.El(davxml.D(n))))
	}
	return set
}

func (q *rq) rootProps() *propSet {
	ps := newPropSet()
	ps.set(davxml.D("current-user-principal"), hrefProp(davxml.D("current-user-principal"), principalHref(q.v.User)))
	ps.set(dResType, davxml.El(dResType, davxml.El(davxml.D("collection"))))
	return ps
}

func (q *rq) principalsProps() *propSet {
	ps := newPropSet()
	ps.set(dResType, davxml.El(dResType, davxml.El(davxml.D("collection"))))
	ps.set(davxml.D("current-user-principal"), hrefProp(davxml.D("current-user-principal"), principalHref(q.v.User)))
	return ps
}

func (q *rq) principalProps() *propSet {
	ps := newPropSet()
	self := principalHref(q.v.User)
	ps.setText(dName, q.user.GetString("name"))
	ps.set(dResType, davxml.El(dResType, davxml.El(davxml.D("collection")), davxml.El(davxml.D("principal"))))
	ps.set(davxml.D("principal-URL"), hrefProp(davxml.D("principal-URL"), self))
	ps.set(davxml.D("current-user-principal"), hrefProp(davxml.D("current-user-principal"), self))
	ps.set(davxml.D("principal-collection-set"), hrefProp(davxml.D("principal-collection-set"), principalsHref))
	ps.set(davxml.C("calendar-home-set"), hrefProp(davxml.C("calendar-home-set"), homeHref(homeCal, q.v.User)))
	ps.set(davxml.CR("addressbook-home-set"), hrefProp(davxml.CR("addressbook-home-set"), homeHref(homeCard, q.v.User)))
	if email := q.user.Email(); email != "" {
		ps.set(davxml.C("calendar-user-address-set"), hrefProp(davxml.C("calendar-user-address-set"), "mailto:"+email))
		ps.set(davxml.CS("email-address-set"), davxml.El(davxml.CS("email-address-set"), davxml.Txt(davxml.CS("email-address"), email)))
	}
	return ps
}

func (q *rq) homeProps(home string) *propSet {
	ps := newPropSet()
	ps.set(dResType, davxml.El(dResType, davxml.El(davxml.D("collection"))))
	if home == homeCal {
		ps.setText(dName, "Calendars")
		ps.set(davxml.D("current-user-privilege-set"), privilege("read", "bind", "unbind"))
	} else {
		ps.setText(dName, "Address books")
		ps.set(davxml.D("current-user-privilege-set"), privilege("read"))
	}
	ps.set(davxml.D("owner"), hrefProp(davxml.D("owner"), principalHref(q.v.User)))
	ps.set(davxml.D("current-user-principal"), hrefProp(davxml.D("current-user-principal"), principalHref(q.v.User)))
	return ps
}

func supportedReports(names ...davxml.Name) *davxml.Elem {
	e := davxml.El(davxml.D("supported-report-set"))
	for _, n := range names {
		e.Kids = append(e.Kids, davxml.El(davxml.D("supported-report"), davxml.El(davxml.D("report"), davxml.El(n))))
	}
	return e
}

// collProps is the property set of a calendar or an address book, with the viewer's own PROPPATCH values laid over it.
func (q *rq) collProps(cv *collView) *propSet {
	ps := q.collBuiltin(cv)
	// The viewer's own values: they replace the built-in ones and add the dead properties.
	for _, e := range q.prefsOf(cv).elems() {
		ps.set(e.Name, e)
	}
	return ps
}

// collBuiltin is the live properties of a collection, before the viewer's own values.
func (q *rq) collBuiltin(cv *collView) *propSet {
	ps := newPropSet()
	c := cv.Collection
	card := cv.isCard()
	kindName := davxml.C("calendar")
	if card {
		kindName = davxml.CR("addressbook")
	}
	ps.set(dResType, davxml.El(dResType, davxml.El(davxml.D("collection")), davxml.El(kindName)))
	ps.setText(dName, q.displayName(cv))
	ps.set(davxml.D("owner"), hrefProp(davxml.D("owner"), q.ownerHref(cv)))
	if q.canWrite(cv) {
		ps.set(davxml.D("current-user-privilege-set"), privilege("read", "write", "write-content", "write-properties", "bind", "unbind"))
	} else {
		ps.set(davxml.D("current-user-privilege-set"), privilege("read", "write-properties"))
	}
	ps.add(davxml.D("sync-token"), true, func(*davxml.Elem) (*davxml.Elem, error) {
		t, err := q.syncToken(cv)
		return davxml.Txt(davxml.D("sync-token"), t), err
	})
	ps.add(davxml.CS("getctag"), true, func(*davxml.Elem) (*davxml.Elem, error) {
		t, err := q.syncToken(cv)
		return davxml.Txt(davxml.CS("getctag"), t), err
	})
	if card {
		ps.set(davxml.D("supported-report-set"), supportedReports(davxml.CR("addressbook-query"), davxml.CR("addressbook-multiget"), davxml.D("sync-collection")))
		ps.set(davxml.CR("supported-address-data"), davxml.El(davxml.CR("supported-address-data"),
			davxml.El(davxml.CR("address-data-type")).With(davxml.Name{Local: "content-type"}, "text/vcard").With(davxml.Name{Local: "version"}, "3.0"),
			davxml.El(davxml.CR("address-data-type")).With(davxml.Name{Local: "content-type"}, "text/vcard").With(davxml.Name{Local: "version"}, "4.0")))
		ps.setText(crBookDesc, c.Description)
		ps.setText(davxml.CR("max-resource-size"), strconv.Itoa(calstore.MaxObjectSize))
	} else {
		ps.set(davxml.D("supported-report-set"), supportedReports(davxml.C("calendar-query"), davxml.C("calendar-multiget"), davxml.C("free-busy-query"), davxml.D("sync-collection")))
		ps.set(davxml.C("supported-calendar-component-set"), davxml.El(davxml.C("supported-calendar-component-set"),
			davxml.El(davxml.C("comp")).With(davxml.Name{Local: "name"}, c.Component)))
		ps.set(davxml.C("supported-calendar-data"), davxml.El(davxml.C("supported-calendar-data"),
			davxml.El(davxml.C("calendar-data")).With(davxml.Name{Local: "content-type"}, "text/calendar").With(davxml.Name{Local: "version"}, "2.0")))
		ps.setText(cCalDesc, c.Description)
		ps.add(davxml.C("calendar-timezone"), true, func(*davxml.Elem) (*davxml.Elem, error) {
			return davxml.Txt(davxml.C("calendar-timezone"), vtimezoneCalendar(q.householdZone())), nil
		})
		ps.setText(davxml.C("max-resource-size"), strconv.Itoa(calstore.MaxObjectSize))
		transp := davxml.C("opaque")
		if c.Source == "computed" {
			transp = davxml.C("transparent")
		}
		ps.set(davxml.C("schedule-calendar-transp"), davxml.El(davxml.C("schedule-calendar-transp"), davxml.El(transp)))
		ps.setText(cCalColor, hueColor(c.Hue))
		ps.setText(cCalOrder, strconv.Itoa(c.Order))
		for name, trigger := range map[davxml.Name]string{cAlarmTimed: c.AlarmTimed, cAlarmDay: c.AlarmDay} {
			ps.add(name, false, func(*davxml.Elem) (*davxml.Elem, error) { return davxml.Txt(name, alarmText(trigger)), nil })
		}
	}
	return ps
}

// objProps is the property set of an object. req is the request, which decides the form of calendar-data.
func (q *rq) objProps(cv *collView, ov objView, expand func(ov objView, req *davxml.Elem) (string, error)) *propSet {
	ps := newPropSet()
	ps.setText(dGetETag, ov.ETag)
	ps.setText(dGetCType, cv.contentType())
	ps.add(dGetLength, true, func(*davxml.Elem) (*davxml.Elem, error) {
		return davxml.Txt(dGetLength, strconv.Itoa(ov.Length)), nil
	})
	if !ov.Modified.IsZero() {
		ps.setText(dGetModified, ov.Modified.UTC().Format(http.TimeFormat))
	}
	ps.set(dResType, davxml.El(dResType))
	if cv.isCard() {
		ps.add(crAddrData, false, func(*davxml.Elem) (*davxml.Elem, error) {
			return davxml.Txt(crAddrData, string(ov.Data)), nil
		})
	} else {
		ps.add(cCalData, false, func(req *davxml.Elem) (*davxml.Elem, error) {
			if expand != nil {
				s, err := expand(ov, req)
				if err != nil {
					return nil, err
				}
				return davxml.Txt(cCalData, s), nil
			}
			return davxml.Txt(cCalData, string(ov.Data)), nil
		})
	}
	return ps
}

// isCardNS reports whether a precondition belongs to the CardDAV namespace for the home.
func preElem(home, local string) *davxml.Elem {
	if home == homeCard {
		return davxml.El(davxml.CR(local))
	}
	return davxml.El(davxml.C(local))
}
