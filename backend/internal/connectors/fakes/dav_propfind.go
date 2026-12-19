// @file dav_propfind.go
// @description PROPFIND for the fake DAV server: the root and the principal (current-user-principal, the home sets that move to a p42 host for iCloud), the homes (their collections) and the collections and objects (resourcetype, displayname, colour, supported components, ctag, sync-token, getetag).
// Used by: dav.go.
package fakes

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"harbour/internal/dav/davxml"
)

func (d *DAV) propfind(w http.ResponseWriter, r *http.Request, body []byte) {
	root, err := davxml.ParseBytes(body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	want := root.Child(davxml.D("prop")).Kids
	p := r.URL.Path
	targets := []string{p}
	if r.Header.Get("Depth") == "1" {
		targets = append(targets, d.childrenOf(p)...)
	}
	var rs []davxml.Response
	for _, t := range targets {
		props, ok := d.propsOf(r.Host, t, want)
		if !ok {
			if t == p {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			continue
		}
		rs = append(rs, davxml.Response{Href: t, Propstats: []davxml.Propstat{{Status: 200, Props: props}}})
	}
	d.multi(w, davxml.Multistatus(rs, ""))
}

// childrenOf lists the members of a home or a collection.
func (d *DAV) childrenOf(p string) []string {
	var out []string
	switch {
	case p == davCalHome || p == davBookHome:
		for cp := range d.colls {
			if strings.HasPrefix(cp, p) {
				out = append(out, cp)
			}
		}
	default:
		if c := d.colls[p]; c != nil {
			for n := range c.objects {
				out = append(out, p+n)
			}
		}
	}
	sort.Strings(out)
	return out
}

// homeURL is the home set as the server writes it: on iCloud an absolute URL on the p42 host.
func (d *DAV) homeURL(host, home string) string {
	if !d.Apple {
		return home
	}
	h := strings.TrimPrefix(host, "p42-")
	return "https://p42-" + h + home
}

func (d *DAV) propsOf(host, p string, want []*davxml.Elem) ([]*davxml.Elem, bool) {
	var out []*davxml.Elem
	add := func(e *davxml.Elem) { out = append(out, e) }
	for _, w := range want {
		switch {
		case p == "/" || p == davPrincipal:
			switch w.Name {
			case davxml.D("current-user-principal"):
				if p == "/" {
					add(davxml.El(w.Name, davxml.Href(davPrincipal)))
				}
			case davxml.C("calendar-home-set"):
				if p == davPrincipal {
					add(davxml.El(w.Name, davxml.Href(d.homeURL(host, davCalHome))))
				}
			case davxml.CR("addressbook-home-set"):
				if p == davPrincipal {
					add(davxml.El(w.Name, davxml.Href(d.homeURL(host, davBookHome))))
				}
			case davxml.D("resourcetype"):
				add(davxml.El(w.Name, davxml.El(davxml.D("collection"))))
			}
		case p == davCalHome || p == davBookHome:
			if w.Name == davxml.D("resourcetype") {
				add(davxml.El(w.Name, davxml.El(davxml.D("collection"))))
			}
		default:
			c, name := d.find(p)
			if c == nil {
				return nil, false
			}
			if name != "" {
				o := c.objects[name]
				if o == nil {
					return nil, false
				}
				if w.Name == davxml.D("getetag") {
					add(davxml.Txt(w.Name, o.etag))
				}
				if w.Name == davxml.D("resourcetype") {
					add(davxml.El(w.Name))
				}
				continue
			}
			switch w.Name {
			case davxml.D("resourcetype"):
				kind := davxml.C("calendar")
				if c.book {
					kind = davxml.CR("addressbook")
				}
				add(davxml.El(w.Name, davxml.El(davxml.D("collection")), davxml.El(kind)))
			case davxml.D("displayname"):
				add(davxml.Txt(w.Name, c.name))
			case davxml.A("calendar-color"):
				if !c.book {
					add(davxml.Txt(w.Name, c.color))
				}
			case davxml.C("supported-calendar-component-set"):
				if !c.book {
					set := davxml.El(w.Name)
					for _, comp := range c.comps {
						set.Kids = append(set.Kids, davxml.El(davxml.C("comp")).With(davxml.Name{Local: "name"}, comp))
					}
					add(set)
				}
			case davxml.CS("getctag"):
				if !d.noCTag {
					add(davxml.Txt(w.Name, "ctag-"+strconv.Itoa(d.epoch)+"-"+strconv.Itoa(c.seq)))
				}
			case davxml.D("sync-token"):
				if !d.noSync {
					add(davxml.Txt(w.Name, d.token(c)))
				}
			}
		}
	}
	if p == "/" || p == davPrincipal || p == davCalHome || p == davBookHome {
		return out, true
	}
	c, name := d.find(p)
	return out, c != nil && (name == "" || c.objects[name] != nil)
}
