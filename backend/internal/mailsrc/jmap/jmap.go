// @file jmap.go
// @description The JMAP adapter of mailsrc.Source and mailsrc.Sender: opening a session through netguard (Basic with the password, Bearer with a token), the account and capabilities it names, and the shared plumbing of the other files.
// Used by: internal/server (as mailsrc.Dialers.JMAP), internal/mail (the sign-in test of an account).
//
// Harbour's own small client of RFC 8620 and 8621: encoding/json over one netguard client, about ten
// methods. One value is both the Source and the Sender of an account. It holds no connection of its own (HTTP
// connections are pooled by the client), so a Source needs no redial after a cancelled call. The session is read once
// at Open; the mailbox list is cached between calls and refreshed by Folders.
package jmap

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"harbour/internal/mailsrc"
	"harbour/internal/netguard"
)

// Options tune a connection; the zero value is what production uses.
type Options struct {
	// TLSConfig replaces the default TLS configuration (tests give the fake's certificate).
	TLSConfig *tls.Config
	// Timeout bounds one HTTP call (default 60 s).
	Timeout time.Duration
}

// Dial is mailsrc.Dialers.JMAP: it reads the session and signs in. The one value is the Source and the Sender.
func Dial(ctx context.Context, a mailsrc.Account) (mailsrc.Source, mailsrc.Sender, error) {
	s, err := Open(ctx, a, Options{})
	if err != nil {
		return nil, nil, err
	}
	return s, s, nil
}

// Source is the JMAP implementation of mailsrc.Source and mailsrc.Sender.
type Source struct {
	acc  mailsrc.Account
	opts Options
	hc   *http.Client
	sess session

	mu    sync.Mutex
	boxes []mailbox
}

var (
	_ mailsrc.Source = (*Source)(nil)
	_ mailsrc.Sender = (*Source)(nil)
)

// session is the part of the JMAP session resource Harbour uses.
type session struct {
	Capabilities    map[string]json.RawMessage `json:"capabilities"`
	PrimaryAccounts map[string]string          `json:"primaryAccounts"`
	APIURL          string                     `json:"apiUrl"`
	DownloadURL     string                     `json:"downloadUrl"`
	UploadURL       string                     `json:"uploadUrl"`
	EventSourceURL  string                     `json:"eventSourceUrl"`

	accountID string
	maxGet    int
	hasSubmit bool
}

// Open is Dial with options.
func Open(ctx context.Context, a mailsrc.Account, opts Options) (*Source, error) {
	if a.JMAPURL == "" {
		return nil, fmt.Errorf("%w: no JMAP address", mailsrc.ErrConnect)
	}
	u, err := url.Parse(a.JMAPURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("%w: %q is not a JMAP session address", mailsrc.ErrConnect, a.JMAPURL)
	}
	if u.Scheme == "http" && !a.LAN {
		return nil, fmt.Errorf("%w: a connection without encryption is only allowed for a server on the local network", mailsrc.ErrTLS)
	}
	s := &Source{acc: a, opts: opts, hc: newClient(a, opts, opts.timeout())}
	if err := s.openSession(ctx, u); err != nil {
		return nil, err
	}
	return s, nil
}

func (o Options) timeout() time.Duration {
	if o.Timeout > 0 {
		return o.Timeout
	}
	return 60 * time.Second
}

// newClient is the one way out: netguard's client, with the account's own hosts allowed when the admin said LAN.
func newClient(a mailsrc.Account, opts Options, timeout time.Duration) *http.Client {
	var hosts []string
	if a.LAN {
		hosts = a.Hosts()
	}
	hc := netguard.NewClient(netguard.Options{Timeout: timeout, AllowHosts: hosts})
	if opts.TLSConfig != nil {
		if tr, ok := hc.Transport.(*http.Transport); ok {
			tr.TLSClientConfig = opts.TLSConfig.Clone()
		}
	}
	return hc
}

// openSession reads the session resource. A provider's .well-known address redirects to its session on another host
// (Fastmail's goes to api.fastmail.com), and Go drops the credentials on such a redirect, so for this one call they are
// put back; the netguard checks on every hop stay. They are put back only on https, or on http to the session's own host
// for a LAN account, and on another host only when the first address was the .well-known discovery path.
func (s *Source) openSession(ctx context.Context, u *url.URL) error {
	hc := *s.hc
	check := s.hc.CheckRedirect
	discovery := strings.HasPrefix(u.Path, "/.well-known/jmap")
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := check(req, via); err != nil {
			return err
		}
		sameHost := req.URL.Host == u.Host
		if !(req.URL.Scheme == "https" && (sameHost || discovery)) && !(req.URL.Scheme == "http" && s.acc.LAN && sameHost) {
			return fmt.Errorf("%w: the server redirects the sign-in to %s, which is not allowed", mailsrc.ErrConnect, req.URL.Host)
		}
		return s.authorize(req.Context(), req)
	}
	raw, err := s.sendWith(ctx, &hc, http.MethodGet, u.String(), "", nil, 1<<20)
	if err != nil {
		return fmt.Errorf("session: %w", err)
	}
	if err := json.Unmarshal(raw, &s.sess); err != nil || s.sess.APIURL == "" {
		return fmt.Errorf("%w: %s does not answer with a JMAP session", mailsrc.ErrProtocol, u.Host)
	}
	if _, ok := s.sess.Capabilities[capCore]; !ok {
		return fmt.Errorf("%w: the server does not offer JMAP core", mailsrc.ErrProtocol)
	}
	s.sess.accountID = s.sess.PrimaryAccounts[capMail]
	if s.sess.accountID == "" {
		return fmt.Errorf("%w: the account has no mail", mailsrc.ErrProtocol)
	}
	_, s.sess.hasSubmit = s.sess.Capabilities[capSubmission]
	s.sess.maxGet = 500
	var core struct {
		MaxObjectsInGet int `json:"maxObjectsInGet"`
	}
	if json.Unmarshal(s.sess.Capabilities[capCore], &core) == nil && core.MaxObjectsInGet > 0 {
		s.sess.maxGet = min(core.MaxObjectsInGet, 500)
	}
	for _, p := range []*string{&s.sess.APIURL, &s.sess.DownloadURL, &s.sess.UploadURL, &s.sess.EventSourceURL} {
		if *p == "" {
			continue
		}
		// Template braces must stay as they are, so only a relative address is resolved (by hand, not through url.URL.String).
		if strings.Contains(*p, "://") {
			continue
		}
		r, err := u.Parse(*p)
		if err != nil || strings.HasPrefix(*p, "//") {
			return fmt.Errorf("%w: bad address in the session", mailsrc.ErrProtocol)
		}
		*p = u.Scheme + "://" + r.Host + r.Path + queryOf(*p)
	}
	return nil
}

// Close ends the session; pooled connections are dropped.
func (s *Source) Close() error {
	s.hc.CloseIdleConnections()
	return nil
}

// args starts the arguments of a method with the account id.
func (s *Source) args(kv ...any) map[string]any {
	m := map[string]any{"accountId": s.sess.accountID}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

// queryOf returns the "?..." part of a relative address, braces untouched.
func queryOf(p string) string {
	if i := strings.Index(p, "?"); i >= 0 {
		return p[i:]
	}
	return ""
}
