// @file dav_test.go
// @description Tests the DAV lookups: a known provider needs no request, SRV records name a server (and its well-known path refines it), /.well-known/caldav redirects to the server's address, a web server that is not DAV finds nothing, and the mail answer is unchanged by all of it.
package discover

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"harbour/internal/netguard"
)

func davDiscoverer(w *world, res resolver) *Discoverer {
	base := w.srv.URL
	client := netguard.NewClient(netguard.Options{AllowHosts: []string{"127.0.0.1"}, Timeout: 5 * time.Second})
	return New(client, Options{Resolver: res, URLs: URLs{
		WellKnownJMAP:    base + "/{domain}/jmap",
		WellKnownCalDAV:  base + "/{domain}/caldav",
		WellKnownCardDAV: base + "/{domain}/carddav",
	}})
}

func davServer(rw http.ResponseWriter, _ *http.Request) {
	rw.Header().Set("DAV", "1, 2, 3, calendar-access, addressbook")
	rw.Header().Set("WWW-Authenticate", `Basic realm="dav"`)
	rw.WriteHeader(http.StatusUnauthorized)
}

func TestDAVKnownProviderNeedsNoRequest(t *testing.T) {
	w := newWorld(t)
	d := davDiscoverer(w, resolver{})
	got := d.DAV(context.Background(), "mila@icloud.com")
	if got.CalDAV != "https://caldav.icloud.com/" || got.CardDAV != "https://contacts.icloud.com/" || got.Source != "provider" {
		t.Errorf("icloud = %+v", got)
	}
	if f := d.DAV(context.Background(), "x@gmail.com"); f.Found() {
		t.Errorf("gmail has DAV through discover: %+v", f)
	}
	if w.hits.Load() != 0 {
		t.Errorf("%d requests for known providers", w.hits.Load())
	}
}

func TestDAVWellKnownRedirect(t *testing.T) {
	w := newWorld(t)
	w.paths["/dav.example/caldav"] = func(rw http.ResponseWriter, r *http.Request) {
		http.Redirect(rw, r, "/dav/cal/", http.StatusMovedPermanently)
	}
	w.paths["/dav.example/carddav"] = func(rw http.ResponseWriter, r *http.Request) {
		http.Redirect(rw, r, "/dav/card/", http.StatusMovedPermanently)
	}
	w.paths["/dav/cal/"] = davServer
	w.paths["/dav/card/"] = davServer
	got := davDiscoverer(w, resolver{}).DAV(context.Background(), "mila@dav.example")
	if got.CalDAV != w.srv.URL+"/dav/cal/" || got.CardDAV != w.srv.URL+"/dav/card/" || got.Source != "well-known" {
		t.Errorf("well-known = %+v", got)
	}
}

func TestDAVNotDAVFindsNothing(t *testing.T) {
	w := newWorld(t)
	// A web server that answers 200 to everything, with no DAV header, is not a CalDAV server.
	w.paths["/web.example/caldav"] = func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write([]byte("<html>hello</html>")) }
	if got := davDiscoverer(w, resolver{}).DAV(context.Background(), "x@web.example"); got.Found() {
		t.Errorf("found %+v", got)
	}
}

func TestDAVSRVWithPort(t *testing.T) {
	w := newWorld(t)
	res := resolver{srv: map[string]*net.SRV{
		"caldavs.srv.example":  {Target: "cal.srv.example.", Port: 8443},
		"carddavs.srv.example": {Target: "card.srv.example.", Port: 443},
	}}
	got := davDiscoverer(w, res).DAV(context.Background(), "x@srv.example")
	if got.CalDAV != "https://cal.srv.example:8443/" || got.CardDAV != "https://card.srv.example/" || got.Source != "srv" {
		t.Errorf("srv = %+v", got)
	}
}

func TestDiscoverCarriesDAVWithoutChangingMail(t *testing.T) {
	w := newWorld(t)
	w.paths["/mix.example/autoconfig"] = xmlHandler
	w.paths["/mix.example/caldav"] = davServer
	res := resolver{mx: map[string][]string{"mix.example": {"mx.mix.example"}}}
	d := davDiscoverer(w, res)
	d.opts.URLs.Autoconfig = w.srv.URL + "/{domain}/autoconfig?emailaddress={address}"
	s, err := d.Discover(context.Background(), "x@mix.example")
	if err != nil || s.Source != "autoconfig" || s.IMAP.Host != "imap.mix.example" {
		t.Fatalf("mail answer changed: %+v, %v", s, err)
	}
	if s.DAV.CalDAV == "" || s.DAV.CardDAV != "" {
		t.Errorf("dav = %+v", s.DAV)
	}
	if icl, _ := d.Discover(context.Background(), "x@icloud.com"); icl.Provider != "icloud" || icl.DAV.CalDAV != "https://caldav.icloud.com/" {
		t.Errorf("icloud = %+v", icl)
	}
}
