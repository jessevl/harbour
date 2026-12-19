// @file unsubscribe.go
// @description One-click unsubscribe (docs/api/mail.md "Unsubscribe"): reads List-Unsubscribe and List-Unsubscribe-Post from a message's headers, decides whether the one-click form (RFC 8058) is safe, and runs POST /api/mail/messages/{id}/unsubscribe.
// Used by: routes_read.go (the body answer carries `unsubscribe`), routes_accounts.go (RegisterRoutes calls registerUnsubscribeRoutes).
//
// Nothing is stored: the answer is read from the message's headers every time. The one-click POST is offered only when
// a DKIM signature that verifies, and that belongs to the sender's own domain, covers both List-Unsubscribe and
// List-Unsubscribe-Post; without it anyone could forge a link that makes Harbour call an address of their choosing.
// The call happens only when the person confirms (the route is the confirmation), goes through netguard, follows no
// redirect, sends no cookie and no Referer, and reads at most 64 KiB of the answer.
package mail

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/mail"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/emersion/go-message"
	"github.com/emersion/go-msgauth/dkim"

	"harbour/internal/household"
	"harbour/internal/netguard"
	"harbour/internal/sanitize"
)

const (
	unsubTimeout    = 10 * time.Second
	unsubMaxAnswer  = 64 << 10
	unsubRatePerMin = 10
	unsubMaxLink    = 2000
	dnsTimeout      = 3 * time.Second
	dkimMaxSigs     = 3
)

// Unsubscribe is what the body answer says about leaving a list.
type Unsubscribe struct {
	// OneClick is true when Harbour can leave the list itself (a verified signature covers both headers).
	OneClick bool `json:"oneClick"`
	// HTTP is the https (else http) link; the client opens it in a new tab when OneClick is false.
	HTTP string `json:"http,omitempty"`
	// Mailto is the mailto: link; the route turns it into a draft.
	Mailto string `json:"mailto,omitempty"`
}

var angleRe = regexp.MustCompile(`<([^<>]*)>`)

// parseListUnsubscribe picks the links out of a List-Unsubscribe value: the first https link (else the first http
// link) and the first mailto link. Anything else, and links with credentials or control characters, is ignored.
func parseListUnsubscribe(value string) (httpLink, mailto string) {
	var plain string
	for _, m := range angleRe.FindAllStringSubmatch(value, -1) {
		link := strings.TrimSpace(m[1])
		if link == "" || len(link) > unsubMaxLink || strings.ContainsAny(link, " \t\r\n\x00") {
			continue
		}
		u, err := url.Parse(link)
		if err != nil {
			continue
		}
		switch strings.ToLower(u.Scheme) {
		case "https":
			if u.Host != "" && u.User == nil && httpLink == "" {
				httpLink = link
			}
		case "http":
			if u.Host != "" && u.User == nil && plain == "" {
				plain = link
			}
		case "mailto":
			if mailto == "" && u.Opaque != "" {
				mailto = link
			}
		}
	}
	if httpLink == "" {
		httpLink = plain
	}
	return httpLink, mailto
}

// lookupTXT is the DNS lookup of the DKIM check: the injected one, else the system resolver. Names that are not
// public DNS names are refused, so a signature cannot make Harbour ask about an internal host.
func (s *Service) lookupTXT(name string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dnsTimeout)
	defer cancel()
	if s.deps.LookupTXT != nil {
		return s.deps.LookupTXT(ctx, name)
	}
	if !publicDNSName(name) {
		return nil, fmt.Errorf("dkim: %q is not a public name", name)
	}
	return (&net.Resolver{}).LookupTXT(ctx, name)
}

var dnsLabelRe = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?$`)

// publicDNSName accepts a dotted host name of letters, digits, hyphens and underscores that is not an address and
// does not end in a name reserved for local networks.
func publicDNSName(name string) bool {
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	if len(name) > 253 || !strings.Contains(name, ".") {
		return false
	}
	if _, err := netip.ParseAddr(name); err == nil {
		return false
	}
	labels := strings.Split(name, ".")
	for _, l := range labels {
		if !dnsLabelRe.MatchString(l) {
			return false
		}
	}
	switch labels[len(labels)-1] {
	case "local", "localhost", "internal", "lan", "home", "localdomain", "arpa", "invalid", "test", "example":
		return false
	}
	return true
}

// dkimCovers reports whether a verified signature of the sender's own domain covers all of the headers.
func (s *Service) dkimCovers(raw []byte, fromDomain string, headers ...string) bool {
	if fromDomain == "" {
		return false
	}
	vs, err := dkim.VerifyWithOptions(bytes.NewReader(raw), &dkim.VerifyOptions{LookupTXT: s.lookupTXT, MaxVerifications: dkimMaxSigs})
	if err != nil && len(vs) == 0 {
		return false
	}
	for _, v := range vs {
		if v.Err != nil {
			continue
		}
		d := strings.ToLower(v.Domain)
		if d == "" || (fromDomain != d && !strings.HasSuffix(fromDomain, "."+d)) {
			continue // the signature is not the sender's
		}
		signed := map[string]bool{}
		for _, k := range v.HeaderKeys {
			signed[strings.ToLower(k)] = true
		}
		ok := true
		for _, h := range headers {
			ok = ok && signed[h]
		}
		if ok {
			return true
		}
	}
	return false
}

// unsubscribeOf reads a raw message; nil when it offers no way to leave.
func (s *Service) unsubscribeOf(raw []byte) *Unsubscribe {
	e, err := message.Read(bytes.NewReader(limitHeader(raw)))
	if e == nil || (err != nil && !message.IsUnknownCharset(err) && !message.IsUnknownEncoding(err)) {
		return nil
	}
	values := e.Header.Values("List-Unsubscribe")
	if len(values) == 0 {
		return nil
	}
	httpLink, mailto := parseListUnsubscribe(strings.Join(values, ","))
	if httpLink == "" && mailto == "" {
		return nil
	}
	u := &Unsubscribe{HTTP: httpLink, Mailto: mailto}
	post := e.Header.Values("List-Unsubscribe-Post")
	// RFC 8058: one header of each, https, and the fixed value. Two copies would make "covered" ambiguous.
	if len(values) == 1 && len(post) == 1 && strings.HasPrefix(strings.ToLower(httpLink), "https://") &&
		strings.EqualFold(strings.TrimSpace(post[0]), "List-Unsubscribe=One-Click") {
		var domain string
		if a, err := mail.ParseAddress(e.Header.Get("From")); err == nil {
			if at := strings.LastIndex(a.Address, "@"); at >= 0 {
				domain = strings.ToLower(a.Address[at+1:])
			}
		}
		u.OneClick = s.dkimCovers(raw, domain, "list-unsubscribe", "list-unsubscribe-post")
	}
	return u
}

// --- the route ---

func registerUnsubscribeRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.POST("/api/mail/messages/{id}/unsubscribe", s.unsubscribeHandler)
}

// unsubClient is the client of the one-click call: netguard's, with no redirect followed and no cookie jar.
func (s *Service) unsubClient() *http.Client {
	s.unsubOnce.Do(func() {
		base := s.deps.UnsubscribeClient
		if base == nil {
			base = netguard.NewClient(netguard.Options{Timeout: unsubTimeout, MaxRedirects: 1})
		}
		c := *base
		c.Jar = nil
		c.Timeout = unsubTimeout
		c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		s.unsubHTTP = &c
	})
	return s.unsubHTTP
}

// minuteRate counts calls of a person in the current minute.
type minuteRate struct {
	mu     sync.Mutex
	minute int64
	counts map[string]int
}

func (r *minuteRate) allow(user string, now time.Time, limit int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if m := now.Unix() / 60; m != r.minute || r.counts == nil {
		r.minute, r.counts = m, map[string]int{}
	}
	r.counts[user]++
	return r.counts[user] <= limit
}

// listError is a failed call to the list, worded for the person.
type listError struct{ detail string }

func (e *listError) Error() string { return e.detail }

// postOneClick calls the list's link once.
func (s *Service) postOneClick(ctx context.Context, link string) error {
	ctx, cancel := context.WithTimeout(ctx, unsubTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, link, strings.NewReader("List-Unsubscribe=One-Click"))
	if err != nil {
		return &listError{"The list's link is not usable."}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Harbour)")
	resp, err := s.unsubClient().Do(req)
	if err != nil {
		if errors.Is(err, netguard.ErrBlocked) {
			return &listError{"The list's address is not one Harbour may call."}
		}
		return &listError{"The list did not answer."}
	}
	defer resp.Body.Close()
	if _, err := netguard.ReadLimited(resp.Body, unsubMaxAnswer); err != nil {
		return &listError{"The list's answer was too large."}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &listError{fmt.Sprintf("The list answered %d.", resp.StatusCode)}
	}
	return nil
}

// mailtoDraft starts a draft to the list's address, from the account the message arrived in when the person may use it.
func (s *Service) mailtoDraft(ctx context.Context, p *household.Person, msg *core.Record, link string) (Draft, error) {
	u, err := url.Parse(link)
	if err != nil || u.Opaque == "" {
		return Draft{}, fieldErr("mailto", "The list's address is not usable.")
	}
	addr, query, _ := strings.Cut(u.Opaque, "?")
	if query == "" {
		query = u.RawQuery
	}
	addr, err = url.PathUnescape(addr)
	parsed, perr := mail.ParseAddress(addr)
	if err != nil || perr != nil {
		return Draft{}, fieldErr("mailto", "The list's address is not usable.")
	}
	q, _ := url.ParseQuery(query)
	subject := firstNonEmpty(strings.TrimSpace(q.Get("subject")), "unsubscribe")
	body := firstNonEmpty(strings.TrimSpace(q.Get("body")), "Please take me off this list.")
	in := NewDraftInput{Kind: "new"}
	if acc, err := s.app.FindRecordById("mail_accounts", msg.GetString("account")); err == nil && canUse(p, acc) {
		in.Account = acc.Id
	}
	d, err := s.CreateDraft(ctx, p, in)
	if err != nil {
		return d, err
	}
	return s.SaveDraft(p, d.ID, DraftInput{Account: d.Account, To: []Recipient{{Address: parsed.Address}}, Subject: subject,
		Body: DraftBody{Text: body, HTML: sanitize.ComposeText(body).HTML}, Version: d.Version})
}

func (s *Service) unsubscribeHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	msg, err := s.loadMessage(p, e.Request.PathValue("id"))
	if err != nil {
		return err
	}
	if !s.unsubRate.allow(p.ID, time.Now(), unsubRatePerMin) {
		return e.JSON(http.StatusTooManyRequests, map[string]any{"status": http.StatusTooManyRequests, "message": "Too many unsubscribes at once."})
	}
	raw, err := s.MessageRaw(e.Request.Context(), msg)
	if err != nil {
		return reply(e, wrapProvider(err))
	}
	// The offer is read again from the message: the client's word is never the address that gets called.
	u := s.unsubscribeOf(raw)
	switch {
	case u != nil && u.OneClick:
		if err := s.postOneClick(e.Request.Context(), u.HTTP); err != nil {
			var le *listError
			detail := "The list did not answer."
			if errors.As(err, &le) {
				detail = le.detail
			}
			return e.JSON(http.StatusBadGateway, map[string]any{"status": http.StatusBadGateway, "message": "The list did not take you off.", "data": map[string]any{"detail": detail}})
		}
		return e.JSON(http.StatusOK, map[string]any{"done": true})
	case u != nil && u.Mailto != "":
		d, err := s.mailtoDraft(e.Request.Context(), p, msg, u.Mailto)
		if err != nil {
			return reply(e, err)
		}
		return e.JSON(http.StatusCreated, d)
	}
	return router.NewApiError(http.StatusConflict, "This message has no unsubscribe Harbour can do; open its link yourself.", nil)
}
