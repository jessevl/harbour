// @file dav_report.go
// @description The REPORTs and the writes of the fake DAV server: sync-collection with tokens that name an epoch (an expired one is valid-sync-token), calendar-multiget and addressbook-multiget, and PUT and DELETE with If-Match and If-None-Match.
// Used by: dav.go.
package fakes

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"harbour/internal/dav/davxml"
)

func (d *DAV) token(c *davColl) string {
	return "https://fake.harbour.test/sync/" + strconv.Itoa(d.epoch) + "/" + sluglike(c.path) + "/" + strconv.Itoa(c.seq)
}

func sluglike(p string) string { return strings.ReplaceAll(strings.Trim(p, "/"), "/", "_") }

// parseToken returns the sequence a token stands for; false when it is not valid any more.
func (d *DAV) parseToken(c *davColl, tok string) (int, bool) {
	if tok == "" {
		return 0, true
	}
	rest, ok := strings.CutPrefix(tok, "https://fake.harbour.test/sync/")
	if !ok {
		return 0, false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 3 || parts[0] != strconv.Itoa(d.epoch) || parts[1] != sluglike(c.path) {
		return 0, false
	}
	n, err := strconv.Atoi(parts[2])
	return n, err == nil && n <= c.seq
}

func (d *DAV) report(w http.ResponseWriter, r *http.Request, body []byte) {
	root, err := davxml.ParseBytes(body)
	c, _ := d.find(r.URL.Path)
	if err != nil || c == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	switch root.Name {
	case davxml.D("sync-collection"):
		if d.noSync {
			w.WriteHeader(http.StatusNotImplemented)
			return
		}
		since, ok := d.parseToken(c, root.Child(davxml.D("sync-token")).Content())
		if !ok {
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write(davxml.Error(davxml.El(davxml.D("valid-sync-token"))))
			return
		}
		var rs []davxml.Response
		for _, name := range sortedNames(c) {
			if o := c.objects[name]; o.changed > since {
				rs = append(rs, davxml.Response{Href: c.path + name, Propstats: []davxml.Propstat{{Status: 200, Props: []*davxml.Elem{davxml.Txt(davxml.D("getetag"), o.etag)}}}})
			}
		}
		for name, seq := range c.tombs {
			if seq > since {
				rs = append(rs, davxml.Response{Href: c.path + name, Status: http.StatusNotFound})
			}
		}
		d.multi(w, davxml.Multistatus(rs, d.token(c)))
	case davxml.C("calendar-multiget"), davxml.CR("addressbook-multiget"):
		dataName := davxml.C("calendar-data")
		if c.book {
			dataName = davxml.CR("address-data")
		}
		var rs []davxml.Response
		for _, h := range root.Children(davxml.D("href")) {
			_, name := d.find(h.Content())
			if o := c.objects[name]; name != "" && o != nil {
				rs = append(rs, davxml.Response{Href: h.Content(), Propstats: []davxml.Propstat{{Status: 200,
					Props: []*davxml.Elem{davxml.Txt(davxml.D("getetag"), o.etag), davxml.Txt(dataName, string(o.data))}}}})
			} else {
				rs = append(rs, davxml.Response{Href: h.Content(), Status: http.StatusNotFound})
			}
		}
		d.multi(w, davxml.Multistatus(rs, ""))
	default:
		w.WriteHeader(http.StatusNotImplemented)
	}
}

func sortedNames(c *davColl) []string {
	names := make([]string, 0, len(c.objects))
	for n := range c.objects {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func (d *DAV) multi(w http.ResponseWriter, b []byte) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = w.Write(b)
}
