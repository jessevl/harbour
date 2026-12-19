// @file discover.go
// @description Finds the mail settings of an address, in the order of docs/api/mail.md: a known provider by domain or MX host, JMAP's .well-known, Thunderbird autoconfig (the provider's, then Mozilla's ISPDB), SRV records, the MX host's own domain, and last a guess. Gmail is refused. Each step has 5 s and the whole search 15 s.
// Used by: internal/mail (POST /api/mail/discover and the settings left out of a new account).
//
// Every HTTP request goes through the netguard client it is given, so a provider's autoconfig that points at a
// private address finds nothing. DNS goes through Resolver so tests need no network.
package discover

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"harbour/internal/mailsrc"
	"harbour/internal/netguard"
)

// Settings are the found settings of an address, shaped like the API answer.
type Settings struct {
	Address  string
	Protocol string // imap or jmap
	Source   string // provider, well-known, autoconfig, ispdb, srv, mx, guess
	JMAPURL  string
	IMAP     mailsrc.Endpoint
	SMTP     mailsrc.Endpoint
	Username string
	Provider string
	Note     string
	SentCopy string // "auto" for providers that file sent mail themselves, else ""
	// DAV is where the address's CalDAV and CardDAV servers are (dav.go); the zero value says none was found.
	DAV DAV
}

// ErrNotFound means nothing answered and the domain has no mail server (404).
var ErrNotFound = errors.New("discover: no settings found")

// RefusedError is returned for an address that is refused on purpose (Gmail, 422).
type RefusedError struct{ Reason string }

func (e *RefusedError) Error() string { return e.Reason }

// Resolver is the part of net.Resolver discover uses.
type Resolver interface {
	LookupSRV(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
}

// URLs are the places to ask, with {domain} and {address} filled in. Tests point them at httptest servers.
type URLs struct {
	WellKnownJMAP, Autoconfig, AutoconfigWellKnown, ISPDB string
	// WellKnownCalDAV and WellKnownCardDAV are RFC 6764's paths; empty skips the step.
	WellKnownCalDAV, WellKnownCardDAV string
}

// DefaultURLs are the real ones.
var DefaultURLs = URLs{
	WellKnownJMAP:       "https://{domain}/.well-known/jmap",
	Autoconfig:          "https://autoconfig.{domain}/mail/config-v1.1.xml?emailaddress={address}",
	AutoconfigWellKnown: "https://{domain}/.well-known/autoconfig/mail/config-v1.1.xml",
	ISPDB:               "https://autoconfig.thunderbird.net/v1.1/{domain}",
	WellKnownCalDAV:     "https://{domain}/.well-known/caldav",
	WellKnownCardDAV:    "https://{domain}/.well-known/carddav",
}

// Options tune a Discoverer; the zero value is production's.
type Options struct {
	Resolver Resolver
	URLs     URLs
	Step     time.Duration // per step (default 5 s)
	Total    time.Duration // whole search (default 15 s)
}

// Discoverer finds settings.
type Discoverer struct {
	http *http.Client
	opts Options
}

// New makes a Discoverer. client must be a netguard client.
func New(client *http.Client, opts Options) *Discoverer {
	if opts.Resolver == nil {
		opts.Resolver = net.DefaultResolver
	}
	if opts.URLs == (URLs{}) {
		opts.URLs = DefaultURLs
	}
	if opts.Step <= 0 {
		opts.Step = 5 * time.Second
	}
	if opts.Total <= 0 {
		opts.Total = 15 * time.Second
	}
	return &Discoverer{http: client, opts: opts}
}

// Discover returns the settings of address, ErrNotFound, or a *RefusedError. A found address also carries where its CalDAV
// and CardDAV servers are (Settings.DAV).
func (d *Discoverer) Discover(ctx context.Context, address string) (Settings, error) {
	s, err := d.discoverMail(ctx, address)
	if err == nil {
		if p := byName(s.Provider); p != nil {
			s.DAV = p.dav
		} else {
			s.DAV = d.DAV(ctx, s.Address)
		}
	}
	return s, err
}

func (d *Discoverer) discoverMail(ctx context.Context, address string) (Settings, error) {
	address = strings.ToLower(strings.TrimSpace(address))
	if a, err := mail.ParseAddress(address); err != nil || a.Address != address {
		return Settings{}, fmt.Errorf("%q is not an e-mail address", address)
	}
	_, domain, _ := strings.Cut(address, "@")
	ctx, cancel := context.WithTimeout(ctx, d.opts.Total)
	defer cancel()

	finish := func(s Settings, source string) (Settings, error) {
		s.Address = address
		if s.Source == "" {
			s.Source = source
		}
		if s.Username == "" {
			s.Username = address
		}
		return s, nil
	}

	// 1. A known provider by domain.
	if p := byDomain(domain); p != nil {
		return fromProvider(p, address)
	}
	mx := d.mxHosts(ctx, domain)
	for _, h := range mx {
		if p := byMX(h); p != nil {
			return fromProvider(p, address)
		}
	}
	// 2. JMAP's .well-known.
	if s, ok := d.wellKnown(ctx, domain); ok {
		return finish(s, "well-known")
	}
	// 3. Autoconfig.
	if s, ok := d.autoconfig(ctx, domain, address); ok {
		return finish(s, "autoconfig")
	}
	// 4. SRV records.
	if s, ok := d.srv(ctx, domain); ok {
		return finish(s, "srv")
	}
	// 5. The MX host's own domain, through the same steps.
	tried := map[string]bool{domain: true}
	for _, h := range mx {
		base := baseDomain(h)
		if base == "" || tried[base] {
			continue
		}
		tried[base] = true
		if p := byDomain(base); p != nil {
			return fromProvider(p, address)
		}
		if s, ok := d.wellKnown(ctx, base); ok {
			s.Source = "mx"
			return finish(s, "mx")
		}
		if s, ok := d.autoconfig(ctx, base, address); ok {
			s.Source = "mx"
			return finish(s, "mx")
		}
	}
	// 6. A guess, only for a domain that takes mail.
	if len(mx) > 0 {
		return finish(Settings{
			Protocol: "imap",
			IMAP:     mailsrc.Endpoint{Host: "imap." + domain, Port: 993, Security: mailsrc.SecurityTLS},
			SMTP:     mailsrc.Endpoint{Host: "smtp." + domain, Port: 465, Security: mailsrc.SecurityTLS},
		}, "guess")
	}
	return Settings{}, ErrNotFound
}

func fromProvider(p *provider, address string) (Settings, error) {
	if p.refuse != "" {
		return Settings{}, &RefusedError{Reason: p.refuse}
	}
	s := p.set
	s.Address, s.Username, s.Provider, s.Source = address, address, p.name, "provider"
	return s, nil
}

// step returns a context for one step.
func (d *Discoverer) step(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, d.opts.Step)
}

func (d *Discoverer) mxHosts(ctx context.Context, domain string) []string {
	sctx, cancel := d.step(ctx)
	defer cancel()
	recs, err := d.opts.Resolver.LookupMX(sctx, domain)
	if err != nil && len(recs) == 0 {
		return nil
	}
	hosts := make([]string, 0, len(recs))
	for _, r := range recs {
		if h := strings.TrimSuffix(strings.ToLower(r.Host), "."); h != "" {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

// baseDomain reduces a host to the domain its owner would use for mail ("mx1.mail.kpnmail.nl" to "kpnmail.nl").
func baseDomain(host string) string {
	parts := strings.Split(host, ".")
	if len(parts) < 2 {
		return ""
	}
	n := 2
	switch parts[len(parts)-2] {
	case "co", "com", "org", "net", "ac", "gov":
		if len(parts) >= 3 && len(parts[len(parts)-1]) == 2 {
			n = 3
		}
	}
	return strings.Join(parts[len(parts)-n:], ".")
}

func (d *Discoverer) fill(tmpl, domain, address string) string {
	return strings.NewReplacer("{domain}", domain, "{address}", url.QueryEscape(address)).Replace(tmpl)
}

type answer struct {
	status int
	url    string // after redirects
	header http.Header
	body   []byte
}

func (d *Discoverer) get(ctx context.Context, rawURL string) (*answer, error) {
	sctx, cancel := d.step(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(sctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json, application/xml, text/xml, */*;q=0.1")
	resp, err := d.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := netguard.ReadLimited(resp.Body, 256<<10)
	if err != nil {
		body = nil
	}
	return &answer{status: resp.StatusCode, url: resp.Request.URL.String(), header: resp.Header, body: body}, nil
}

// wellKnown asks https://<domain>/.well-known/jmap: a JMAP server answers 401 with a challenge, or 200 with the session.
func (d *Discoverer) wellKnown(ctx context.Context, domain string) (Settings, bool) {
	a, err := d.get(ctx, d.fill(d.opts.URLs.WellKnownJMAP, domain, ""))
	if err != nil {
		return Settings{}, false
	}
	isJMAP := (a.status == http.StatusUnauthorized && a.header.Get("WWW-Authenticate") != "") ||
		(a.status == http.StatusOK && strings.Contains(string(a.body), "urn:ietf:params:jmap:core"))
	if !isJMAP {
		return Settings{}, false
	}
	return Settings{Protocol: "jmap", JMAPURL: a.url}, true
}

// autoconfig asks the provider's autoconfig URLs, then Mozilla's database.
func (d *Discoverer) autoconfig(ctx context.Context, domain, address string) (Settings, bool) {
	for _, c := range []struct{ tmpl, source string }{
		{d.opts.URLs.Autoconfig, "autoconfig"}, {d.opts.URLs.AutoconfigWellKnown, "autoconfig"}, {d.opts.URLs.ISPDB, "ispdb"},
	} {
		a, err := d.get(ctx, d.fill(c.tmpl, domain, address))
		if err != nil || a.status != http.StatusOK {
			continue
		}
		if s, err := parseAutoconfig(a.body, address); err == nil {
			s.Source = c.source
			return s, true
		}
	}
	return Settings{}, false
}

// srv reads RFC 6186 and RFC 8314 records. It needs a JMAP or IMAP service; a missing submission service is guessed.
func (d *Discoverer) srv(ctx context.Context, domain string) (Settings, bool) {
	look := func(service string) (host string, port int) {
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
	if h, p := look("jmap"); h != "" {
		u := "https://" + h
		if p != 0 && p != 443 {
			u = fmt.Sprintf("https://%s:%d", h, p)
		}
		return Settings{Protocol: "jmap", JMAPURL: u + "/.well-known/jmap"}, true
	}
	var s Settings
	if h, p := look("imaps"); h != "" {
		s.IMAP = mailsrc.Endpoint{Host: h, Port: p, Security: mailsrc.SecurityTLS}
	} else if h, p := look("imap"); h != "" {
		s.IMAP = mailsrc.Endpoint{Host: h, Port: p, Security: mailsrc.SecuritySTARTTLS}
	} else {
		return Settings{}, false
	}
	if h, p := look("submissions"); h != "" {
		s.SMTP = mailsrc.Endpoint{Host: h, Port: p, Security: mailsrc.SecurityTLS}
	} else if h, p := look("submission"); h != "" {
		s.SMTP = mailsrc.Endpoint{Host: h, Port: p, Security: mailsrc.SecuritySTARTTLS}
	} else {
		s.SMTP = mailsrc.Endpoint{Host: "smtp." + domain, Port: 465, Security: mailsrc.SecurityTLS}
	}
	s.Protocol = "imap"
	return s, true
}
