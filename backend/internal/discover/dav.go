// @file dav.go
// @description Finds the CalDAV and CardDAV servers of an address (RFC 6764) for onboarding's "Something else" and the generic CalDAV connector: a known provider, then SRV records (_caldavs._tcp, _carddavs._tcp) and /.well-known/caldav and /.well-known/carddav, whose redirect is the server's address.
// Used by: discover.go (Settings.DAV), connectors/icloud (POST /api/connect/caldav).
//
// The mail search is untouched: this runs after it, on its own budget, and a failure here leaves the mail answer as it was. Every
// request goes through the same netguard client; a server whose address is private is found only when the admin allowed the
// local network for the connector.
package discover

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// DAV is where an address's calendar and contacts servers are. An empty field means none was found.
type DAV struct {
	CalDAV, CardDAV string // absolute URLs
	Source          string // provider, srv or well-known
}

// Found reports whether either server was found.
func (d DAV) Found() bool { return d.CalDAV != "" || d.CardDAV != "" }

// davBudget bounds the whole DAV search.
const davBudget = 10 * time.Second

// DAV looks for the CalDAV and CardDAV servers of an address. It never fails: nothing found is the zero DAV.
func (d *Discoverer) DAV(ctx context.Context, address string) DAV {
	_, domain, ok := strings.Cut(strings.ToLower(strings.TrimSpace(address)), "@")
	if !ok || domain == "" {
		return DAV{}
	}
	return d.davOf(ctx, domain)
}

func (d *Discoverer) davOf(ctx context.Context, domain string) DAV {
	if p := byDomain(domain); p != nil {
		if p.refuse != "" {
			return DAV{}
		}
		return p.dav
	}
	ctx, cancel := context.WithTimeout(ctx, davBudget)
	defer cancel()
	var out DAV
	for _, k := range []struct {
		srv, wellKnown string
		target         *string
	}{
		{"caldavs", d.opts.URLs.WellKnownCalDAV, &out.CalDAV},
		{"carddavs", d.opts.URLs.WellKnownCardDAV, &out.CardDAV},
	} {
		host, port := d.davSRV(ctx, k.srv, domain)
		if host != "" {
			*k.target, out.Source = fmt.Sprintf("https://%s/", hostPort(host, port)), "srv"
			if u := d.davWellKnown(ctx, k.wellKnown, host); u != "" { // the context path, when the server names one
				*k.target = u
			}
			continue
		}
		if u := d.davWellKnown(ctx, k.wellKnown, domain); u != "" {
			*k.target, out.Source = u, "well-known"
		}
	}
	return out
}

func hostPort(host string, port int) string {
	if port == 0 || port == 443 {
		return host
	}
	return fmt.Sprintf("%s:%d", host, port)
}

// davSRV reads the SRV record of a DAV service over TLS.
func (d *Discoverer) davSRV(ctx context.Context, service, domain string) (string, int) {
	sctx, cancel := d.step(ctx)
	defer cancel()
	_, recs, err := d.opts.Resolver.LookupSRV(sctx, service, "tcp", domain)
	if err != nil && len(recs) == 0 {
		return "", 0
	}
	for _, r := range recs {
		if h := strings.TrimSuffix(r.Target, "."); h != "" {
			return h, int(r.Port)
		}
	}
	return "", 0
}

// davWellKnown asks a host's /.well-known path and returns the address it ends at when a DAV server answers there.
func (d *Discoverer) davWellKnown(ctx context.Context, tmpl, host string) string {
	if tmpl == "" {
		return ""
	}
	a, err := d.get(ctx, d.fill(tmpl, host, ""))
	if err != nil {
		return ""
	}
	dav := a.header.Get("DAV") != "" || a.header.Get("WWW-Authenticate") != ""
	switch {
	case a.status == http.StatusMultiStatus:
	case dav && (a.status == http.StatusOK || a.status == http.StatusUnauthorized || a.status == http.StatusForbidden || a.status == http.StatusMethodNotAllowed):
	default:
		return ""
	}
	return a.url
}
