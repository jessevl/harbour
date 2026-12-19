// @file lookup.go
// @description Finds the logo of an organisation domain on the organisation's own DNS and site, never through a
// third-party icon service: (1) BIMI, the TXT record default._bimi.<domain> with v=BIMI1 and an https l= URL,
// whose SVG is at most 32 KB; (2) the icons the home page names in its head (https://<domain>/, else www.), largest
// first and at least 64 px; (3) /apple-touch-icon.png, at least 64 px; (4) /favicon.ico, only with an image of 48 px
// or more. Every fetch goes through the netguard client it is given (no private addresses, redirects checked), with a
// short timeout, no cookies and no Referer; every answer is sniffed against the allow-list, so the server's
// Content-Type is never trusted.
// Used by: service.go (the real lookup), cmd wiring through internal/server.
package logos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"harbour/internal/netguard"
)

// Logo is a found logo: its bytes and their sniffed type.
type Logo struct {
	Data []byte
	Type string
}

// ErrNoLogo is returned when a domain has no logo worth showing.
var ErrNoLogo = errors.New("logos: no logo")

const (
	stepTimeout = 5 * time.Second
	maxSVG      = 32 << 10
	maxRaster   = 256 << 10
	maxPage     = 256 << 10
	minIcon     = 64
	minFavicon  = 48
	maxTried    = 4 // icons named by a page that are fetched at most
	userAgent   = "Mozilla/5.0 (compatible; Harbour)"
)

// Finder looks logos up on the internet.
type Finder struct {
	// Client fetches pages and pictures; it must be a netguard client (NewFinder makes one).
	Client *http.Client
	// LookupTXT answers DNS TXT questions; nil uses the system resolver.
	LookupTXT func(ctx context.Context, name string) ([]string, error)
}

// NewFinder is the production finder: a netguard client with a 5-second timeout and three redirects at most.
func NewFinder() *Finder {
	c := netguard.NewClient(netguard.Options{Timeout: stepTimeout, MaxRedirects: 3})
	check := c.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		req.Header.Del("Referer") // net/http adds one when it follows a redirect
		return check(req, via)
	}
	return &Finder{Client: c}
}

// Find looks for the logo of a registrable domain. Domains that never reach the public internet are not asked about.
func (f *Finder) Find(ctx context.Context, domain string) (Logo, error) {
	if !ValidDomain(domain) || Reserved(domain) {
		return Logo{}, ErrNoLogo
	}
	if l, err := f.bimi(ctx, domain); err == nil {
		return l, nil
	}
	return f.site(ctx, domain)
}

// bimi reads the domain's BIMI record and fetches its SVG.
func (f *Finder) bimi(ctx context.Context, domain string) (Logo, error) {
	ctx, cancel := context.WithTimeout(ctx, stepTimeout)
	defer cancel()
	lookup := f.LookupTXT
	if lookup == nil {
		lookup = (&net.Resolver{}).LookupTXT
	}
	records, err := lookup(ctx, "default._bimi."+domain)
	if err != nil {
		return Logo{}, fmt.Errorf("bimi %s: %w", domain, err)
	}
	for _, r := range records {
		u := bimiLocation(r)
		if u == "" {
			continue
		}
		b, err := f.get(ctx, u, maxSVG)
		if err == nil && Sniff(b) == "image/svg+xml" {
			return Logo{Data: b, Type: "image/svg+xml"}, nil
		}
	}
	return Logo{}, ErrNoLogo
}

// bimiLocation is the https l= URL of a v=BIMI1 record, "" when the record is not one or names none.
func bimiLocation(record string) string {
	tags := strings.Split(record, ";")
	if len(tags) == 0 || !strings.EqualFold(strings.ReplaceAll(strings.TrimSpace(tags[0]), " ", ""), "v=BIMI1") {
		return ""
	}
	for _, t := range tags[1:] {
		k, v, ok := strings.Cut(strings.TrimSpace(t), "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), "l") {
			continue
		}
		u, err := url.Parse(strings.TrimSpace(v))
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return ""
		}
		return u.String()
	}
	return ""
}

// site tries the icons of the home page, then the well-known paths.
func (f *Finder) site(ctx context.Context, domain string) (Logo, error) {
	base := &url.URL{Scheme: "https", Host: domain, Path: "/"}
	page, final, err := f.page(ctx, base.String())
	if err != nil {
		page, final, err = f.page(ctx, "https://www."+domain+"/")
	}
	if err == nil {
		base = final // where the page really is, after redirects: its well-known paths are there too
		for _, c := range iconCandidates(page, final, minIcon, maxTried) {
			if l, err := f.picture(ctx, c.url, minIcon); err == nil {
				return l, nil
			}
		}
	}
	root := &url.URL{Scheme: base.Scheme, Host: base.Host}
	if l, err := f.picture(ctx, root.JoinPath("apple-touch-icon.png").String(), minIcon); err == nil {
		return l, nil
	}
	return f.picture(ctx, root.JoinPath("favicon.ico").String(), minFavicon)
}

// page fetches the start of an HTML page (at most maxPage bytes; the head is what matters) and the URL it ended at.
func (f *Finder) page(ctx context.Context, u string) ([]byte, *url.URL, error) {
	ctx, cancel := context.WithTimeout(ctx, stepTimeout)
	defer cancel()
	resp, err := f.do(ctx, u, "text/html,application/xhtml+xml;q=0.9")
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html") {
		return nil, nil, ErrNoLogo
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", u, err)
	}
	return b, resp.Request.URL, nil
}

// picture fetches an icon and keeps it when it is an allowed type of at least minPx.
func (f *Finder) picture(ctx context.Context, u string, minPx int) (Logo, error) {
	ctx, cancel := context.WithTimeout(ctx, stepTimeout)
	defer cancel()
	b, err := f.get(ctx, u, maxRaster)
	if err != nil {
		return Logo{}, err
	}
	typ := Sniff(b)
	if typ == "" || (typ == "image/svg+xml" && len(b) > maxSVG) || !sharpEnough(b, typ, minPx) {
		return Logo{}, ErrNoLogo
	}
	return Logo{Data: b, Type: typ}, nil
}

// get fetches a picture's bytes, refusing more than max.
func (f *Finder) get(ctx context.Context, u string, max int64) ([]byte, error) {
	resp, err := f.do(ctx, u, "image/svg+xml,image/png,image/webp,image/*;q=0.8")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return netguard.ReadLimited(resp.Body, max)
}

// do makes one GET and refuses anything but 200.
func (f *Finder) do(ctx context.Context, u, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", u, err)
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", userAgent)
	resp, err := f.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", u, err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("fetch %s: %w (status %d)", u, ErrNoLogo, resp.StatusCode)
	}
	return resp, nil
}
