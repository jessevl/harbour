// @file client.go
// @description Harbour's small CalDAV and CardDAV client: one authenticated request with the failures sorted into the few kinds a caller acts on (refused, unreachable, rate limited, precondition failed, not found), and the XML helpers that read a multistatus.
// Used by: discover.go, objects.go (this package), connectors/icloud.
//
// Why not go-webdav's client: it has no sync-collection and returns objects parsed by go-ical, which writes them again in its
// own way, so an unknown property would not survive. This client passes the server's calendar-data and
// address-data through as bytes. It imports only dav/davxml, so it knows nothing of connectors; the provider turns these
// errors into the framework's.
package davclient

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"harbour/internal/dav/davxml"
	"harbour/internal/netguard"
)

// MaxBody caps one answer (a multiget batch of 100 objects).
const MaxBody = 25 << 20

// Errors a caller acts on.
var (
	// ErrUnauthorized: the server refused the user name or password (401).
	ErrUnauthorized = errors.New("davclient: the server refused the sign-in")
	// ErrUnreachable: no answer, a cut-off answer or a 5xx.
	ErrUnreachable = errors.New("davclient: the server did not answer")
	// ErrPrecondition: If-Match or If-None-Match failed (412).
	ErrPrecondition = errors.New("davclient: the object changed")
	// ErrNotFound: 404 or 410 for a single resource.
	ErrNotFound = errors.New("davclient: not found")
	// ErrTokenInvalid: the sync token is not valid any more (the valid-sync-token precondition).
	ErrTokenInvalid = errors.New("davclient: the sync token is not valid")
	// ErrNoSync: the collection has no sync-collection report.
	ErrNoSync = errors.New("davclient: no sync-collection")
)

// StatusError is any other answer that is not a success (a 403 on a read-only calendar, a 400, a 409): its status.
type StatusError struct{ Status int }

func (e *StatusError) Error() string {
	return fmt.Sprintf("davclient: the server answered %d", e.Status)
}

// RateLimitError is a 429 with the wait the server asked for.
type RateLimitError struct{ After time.Duration }

func (e *RateLimitError) Error() string { return "davclient: rate limited" }

// Client talks to one DAV account.
type Client struct {
	HTTP     *http.Client
	User     string
	Password string // never logged
}

// Resp is an answer.
type Resp struct {
	Status int
	Header http.Header
	Body   []byte
	URL    *url.URL // after redirects
}

// Do sends a request. Statuses outside 2xx come back as errors, except those listed in allow.
func (c *Client) Do(ctx context.Context, method, rawURL string, hdr map[string]string, body []byte, allow ...int) (*Resp, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	// The server names its own hrefs; one that says http must not get the password in clear.
	if req.URL.Scheme != "https" {
		return nil, fmt.Errorf("%w: credentials are sent over https only (%s)", ErrUnreachable, req.URL.Host)
	}
	req.SetBasicAuth(c.User, c.Password)
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %s %s", ErrUnreachable, method, req.URL.Host)
	}
	defer resp.Body.Close()
	raw, err := netguard.ReadLimited(resp.Body, MaxBody)
	if err != nil {
		return nil, fmt.Errorf("%w: the answer was cut off or too large", ErrUnreachable)
	}
	r := &Resp{Status: resp.StatusCode, Header: resp.Header, Body: raw, URL: resp.Request.URL}
	if resp.StatusCode/100 == 2 {
		return r, nil
	}
	for _, s := range allow {
		if s == resp.StatusCode {
			return r, nil
		}
	}
	return r, statusError(r)
}

func statusError(r *Resp) error {
	switch {
	case r.Status == http.StatusUnauthorized:
		return ErrUnauthorized
	case r.Status == http.StatusTooManyRequests:
		after := 30 * time.Second
		if n, err := strconv.Atoi(r.Header.Get("Retry-After")); err == nil && n > 0 {
			after = time.Duration(min(n, 3600)) * time.Second
		}
		return &RateLimitError{After: after}
	case r.Status >= 500 && r.Status != http.StatusNotImplemented:
		return fmt.Errorf("%w: status %d", ErrUnreachable, r.Status)
	case r.Status == http.StatusPreconditionFailed:
		return ErrPrecondition
	case r.Status == http.StatusNotFound || r.Status == http.StatusGone:
		return ErrNotFound
	}
	return &StatusError{Status: r.Status}
}

// response is one D:response of a multistatus: its href, its own status (a deletion in sync-collection) and the properties
// of its successful propstats.
type response struct {
	Href   string
	Status int
	Props  map[davxml.Name]*davxml.Elem
}

// statusCode reads "HTTP/1.1 404 Not Found".
func statusCode(line string) int {
	f := strings.Fields(line)
	if len(f) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(f[1])
	return n
}

// multistatus parses a 207 body. base resolves relative hrefs; each href comes back as an absolute URL.
func multistatus(body []byte, base *url.URL) ([]response, string, error) {
	root, err := davxml.ParseBytes(body)
	if err != nil {
		return nil, "", fmt.Errorf("%w: unreadable answer", ErrUnreachable)
	}
	var out []response
	for _, rs := range root.Children(davxml.D("response")) {
		r := response{Props: map[davxml.Name]*davxml.Elem{}, Status: statusCode(rs.Child(davxml.D("status")).Content())}
		r.Href = resolve(base, rs.Child(davxml.D("href")).Content())
		for _, ps := range rs.Children(davxml.D("propstat")) {
			if code := statusCode(ps.Child(davxml.D("status")).Content()); code/100 != 2 {
				continue
			}
			for _, p := range ps.Child(davxml.D("prop")).Kids {
				r.Props[p.Name] = p
			}
		}
		out = append(out, r)
	}
	return out, root.Child(davxml.D("sync-token")).Content(), nil
}

// resolve makes an absolute URL of an href.
func resolve(base *url.URL, href string) string {
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return href
	}
	return base.ResolveReference(u).String()
}

func parse(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		return &url.URL{}
	}
	return u
}

// propfind sends a PROPFIND for props at depth and reads the answer.
func (c *Client) propfind(ctx context.Context, rawURL, depth string, props ...*davxml.Elem) ([]response, error) {
	body := davxml.Document(davxml.El(davxml.D("propfind"), davxml.El(davxml.D("prop"), props...)))
	r, err := c.Do(ctx, "PROPFIND", rawURL, map[string]string{"Depth": depth}, body)
	if err != nil {
		return nil, err
	}
	rs, _, err := multistatus(r.Body, r.URL)
	return rs, err
}

// hrefOf reads the first D:href inside a property such as current-user-principal.
func hrefOf(p *davxml.Elem) string {
	if p == nil {
		return ""
	}
	if h := p.Child(davxml.D("href")); h != nil {
		return h.Content()
	}
	return ""
}
