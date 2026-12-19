// @file discover_test.go
// @description Tests address discovery with a map resolver and an httptest server: each source in order, Gmail refused, nothing found, the step and total budgets under a slow server, and the autoconfig parser.
package discover

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"harbour/internal/mailsrc"
	"harbour/internal/netguard"
)

type resolver struct {
	mx  map[string][]string
	srv map[string]*net.SRV // "service.domain"
}

func (r resolver) LookupMX(_ context.Context, name string) ([]*net.MX, error) {
	hosts, ok := r.mx[name]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
	}
	var out []*net.MX
	for _, h := range hosts {
		out = append(out, &net.MX{Host: h + ".", Pref: 10})
	}
	return out, nil
}

func (r resolver) LookupSRV(_ context.Context, service, _, name string) (string, []*net.SRV, error) {
	if s, ok := r.srv[service+"."+name]; ok {
		return "", []*net.SRV{s}, nil
	}
	return "", nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

const xmlConfig = `<?xml version="1.0"?><clientConfig><emailProvider id="x"><displayName>X</displayName>
<incomingServer type="imap"><hostname>imap.%EMAILDOMAIN%</hostname><port>993</port><socketType>SSL</socketType><username>%EMAILLOCALPART%</username><authentication>password-cleartext</authentication></incomingServer>
<incomingServer type="pop3"><hostname>pop.%EMAILDOMAIN%</hostname><port>995</port><socketType>SSL</socketType></incomingServer>
<outgoingServer type="smtp"><hostname>smtp.%EMAILDOMAIN%</hostname><port>587</port><socketType>STARTTLS</socketType><username>%EMAILADDRESS%</username></outgoingServer>
</emailProvider></clientConfig>`

// world is a fake internet: which paths answer.
type world struct {
	srv  *httptest.Server
	hits atomic.Int32
	// paths maps "/<domain>/<kind>" to a handler.
	paths map[string]http.HandlerFunc
	slow  time.Duration
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{paths: map[string]http.HandlerFunc{}}
	w.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.hits.Add(1)
		if w.slow > 0 {
			select {
			case <-time.After(w.slow):
			case <-r.Context().Done():
				return
			}
		}
		if h, ok := w.paths[r.URL.Path]; ok {
			h(rw, r)
			return
		}
		http.NotFound(rw, r)
	}))
	t.Cleanup(w.srv.Close)
	return w
}

func (w *world) discoverer(res resolver, step, total time.Duration) *Discoverer {
	base := w.srv.URL
	client := netguard.NewClient(netguard.Options{AllowHosts: []string{"127.0.0.1"}, Timeout: 5 * time.Second})
	return New(client, Options{Resolver: res, Step: step, Total: total, URLs: URLs{
		WellKnownJMAP:       base + "/{domain}/jmap",
		Autoconfig:          base + "/{domain}/autoconfig?emailaddress={address}",
		AutoconfigWellKnown: base + "/{domain}/wk-autoconfig",
		ISPDB:               base + "/{domain}/ispdb",
	}})
}

func xmlHandler(rw http.ResponseWriter, _ *http.Request) {
	rw.Header().Set("Content-Type", "application/xml")
	_, _ = rw.Write([]byte(xmlConfig))
}

func jmapHandler(rw http.ResponseWriter, _ *http.Request) {
	rw.Header().Set("WWW-Authenticate", `Basic realm="jmap"`)
	rw.WriteHeader(http.StatusUnauthorized)
}

func TestKnownProvidersNeedNoNetwork(t *testing.T) {
	w := newWorld(t)
	d := w.discoverer(resolver{mx: map[string][]string{}}, 0, 0)
	for addr, want := range map[string]struct{ provider, imapHost string }{
		"jelle@outlook.com":   {"microsoft", "outlook.office365.com"},
		"jelle@hotmail.com":   {"microsoft", "outlook.office365.com"},
		"jelle@icloud.com":    {"icloud", "imap.mail.me.com"},
		"jelle@me.com":        {"icloud", "imap.mail.me.com"},
		"jelle@fastmail.com":  {"fastmail", "imap.fastmail.com"},
		"jelle@kpnmail.nl":    {"kpn", "imap.kpnmail.nl"},
		"jelle@ziggo.nl":      {"ziggo", "imap.ziggo.nl"},
		"jelle@xs4all.nl":     {"xs4all", "imap.xs4all.nl"},
		"Jelle@Outlook.com  ": {"microsoft", "outlook.office365.com"},
	} {
		s, err := d.Discover(context.Background(), addr)
		if err != nil {
			t.Errorf("%s: %v", addr, err)
			continue
		}
		if s.Provider != want.provider || s.IMAP.Host != want.imapHost || s.Source != "provider" || s.Username != strings.ToLower(strings.TrimSpace(addr)) {
			t.Errorf("%s = %+v", addr, s)
		}
	}
	if w.hits.Load() != 0 {
		t.Errorf("a known provider made %d requests", w.hits.Load())
	}
	s, _ := d.Discover(context.Background(), "a@outlook.com")
	if s.SentCopy != "auto" || s.SMTP.Security != mailsrc.SecuritySTARTTLS {
		t.Errorf("outlook sent copy / smtp = %q %+v", s.SentCopy, s.SMTP)
	}
	if f, _ := d.Discover(context.Background(), "a@fastmail.com"); f.Protocol != "jmap" || f.JMAPURL == "" {
		t.Errorf("fastmail = %+v", f)
	}
}

func TestProviderByMXHost(t *testing.T) {
	w := newWorld(t)
	res := resolver{mx: map[string][]string{
		"verbeek.example": {"verbeek-example.mail.protection.outlook.com"},
		"mail.example":    {"in1-smtp.messagingengine.com"},
	}}
	d := w.discoverer(res, 0, 0)
	if s, err := d.Discover(context.Background(), "jelle@verbeek.example"); err != nil || s.Provider != "microsoft" {
		t.Errorf("office365 MX = %+v, %v", s, err)
	}
	if s, err := d.Discover(context.Background(), "jelle@mail.example"); err != nil || s.Provider != "fastmail" {
		t.Errorf("fastmail MX = %+v, %v", s, err)
	}
}

func TestGmailIsRefused(t *testing.T) {
	w := newWorld(t)
	res := resolver{mx: map[string][]string{"workspace.example": {"aspmx.l.google.com", "alt1.aspmx.l.google.com"}}}
	d := w.discoverer(res, 0, 0)
	for _, addr := range []string{"jelle@gmail.com", "jelle@googlemail.com", "jelle@workspace.example"} {
		_, err := d.Discover(context.Background(), addr)
		var ref *RefusedError
		if !errors.As(err, &ref) || ref.Reason != GmailRefusal {
			t.Errorf("%s: %v, want the Gmail refusal", addr, err)
		}
	}
}

func TestSourcesInOrder(t *testing.T) {
	w := newWorld(t)
	res := resolver{mx: map[string][]string{"family.example": {"mail.family.example"}}}
	var d *Discoverer
	ask := func() Settings {
		t.Helper()
		s, err := d.Discover(context.Background(), "jelle@family.example")
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	// Everything answers: JMAP's well-known wins, and its redirect is followed to the session URL.
	w.paths["/family.example/jmap"] = func(rw http.ResponseWriter, r *http.Request) { http.Redirect(rw, r, "/session", http.StatusFound) }
	w.paths["/session"] = jmapHandler
	w.paths["/family.example/autoconfig"] = xmlHandler
	w.paths["/family.example/wk-autoconfig"] = xmlHandler
	w.paths["/family.example/ispdb"] = xmlHandler
	res.srv = map[string]*net.SRV{"imaps.family.example": {Target: "srv.family.example.", Port: 993}}
	d = w.discoverer(res, 0, 0)
	if s := ask(); s.Source != "well-known" || s.Protocol != "jmap" || s.JMAPURL != w.srv.URL+"/session" || s.Username != "jelle@family.example" {
		t.Errorf("well-known = %+v", s)
	}
	// Without JMAP: the autoconfig, with its placeholders filled in and the SMTP server read.
	delete(w.paths, "/family.example/jmap")
	s := ask()
	if s.Source != "autoconfig" || s.Protocol != "imap" || s.IMAP.Host != "imap.family.example" || s.IMAP.Security != "tls" || s.Username != "jelle" ||
		s.SMTP.Host != "smtp.family.example" || s.SMTP.Port != 587 || s.SMTP.Security != "starttls" {
		t.Errorf("autoconfig = %+v", s)
	}
	// Only the well-known autoconfig path, then only the ISPDB.
	delete(w.paths, "/family.example/autoconfig")
	if s := ask(); s.Source != "autoconfig" {
		t.Errorf("well-known autoconfig = %+v", s)
	}
	delete(w.paths, "/family.example/wk-autoconfig")
	if s := ask(); s.Source != "ispdb" {
		t.Errorf("ispdb = %+v", s)
	}
	// Then SRV.
	delete(w.paths, "/family.example/ispdb")
	if s := ask(); s.Source != "srv" || s.IMAP.Host != "srv.family.example" || s.IMAP.Security != "tls" || s.SMTP.Host != "smtp.family.example" {
		t.Errorf("srv = %+v", s)
	}
	// SRV with both services.
	res.srv["submissions.family.example"] = &net.SRV{Target: "submit.family.example.", Port: 465}
	if s := ask(); s.SMTP.Host != "submit.family.example" || s.SMTP.Port != 465 || s.SMTP.Security != "tls" {
		t.Errorf("srv submissions = %+v", s)
	}
	// Then the guess, because the domain has a mail server.
	res.srv = nil
	d = w.discoverer(res, 0, 0)
	s = ask()
	if s.Source != "guess" || s.IMAP.Host != "imap.family.example" || s.IMAP.Port != 993 || s.SMTP.Host != "smtp.family.example" || s.SMTP.Port != 465 {
		t.Errorf("guess = %+v", s)
	}
}

func TestMXDomainIsTriedThroughTheSameSteps(t *testing.T) {
	w := newWorld(t)
	res := resolver{mx: map[string][]string{"family.example": {"mx1.mail.hosting.example"}}}
	w.paths["/hosting.example/autoconfig"] = func(rw http.ResponseWriter, _ *http.Request) {
		_, _ = rw.Write([]byte(strings.ReplaceAll(xmlConfig, "%EMAILDOMAIN%", "hosting.example")))
	}
	d := w.discoverer(res, 0, 0)
	s, err := d.Discover(context.Background(), "jelle@family.example")
	if err != nil || s.Source != "mx" || s.IMAP.Host != "imap.hosting.example" {
		t.Errorf("mx = %+v, %v", s, err)
	}
	// An MX host in a known provider's domain.
	res.mx["kpn.example"] = []string{"smtp.kpnmail.nl"}
	if s, err := w.discoverer(res, 0, 0).Discover(context.Background(), "jelle@kpn.example"); err != nil || s.Provider != "kpn" {
		t.Errorf("mx known provider = %+v, %v", s, err)
	}
}

func TestNothingFoundAndBadAddress(t *testing.T) {
	w := newWorld(t)
	d := w.discoverer(resolver{mx: map[string][]string{}}, 0, 0)
	if _, err := d.Discover(context.Background(), "jelle@nowhere.example"); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	for _, bad := range []string{"", "jelle", "jelle@", "Jelle <jelle@x.example>"} {
		if _, err := d.Discover(context.Background(), bad); err == nil || errors.Is(err, ErrNotFound) {
			t.Errorf("%q: %v, want a validation error", bad, err)
		}
	}
}

func TestBudgetsUnderASlowServer(t *testing.T) {
	w := newWorld(t)
	w.slow = 2 * time.Second
	res := resolver{mx: map[string][]string{"slow.example": {"mx.slow.example"}}}
	d := w.discoverer(res, 80*time.Millisecond, 400*time.Millisecond)
	start := time.Now()
	s, err := d.Discover(context.Background(), "jelle@slow.example")
	took := time.Since(start)
	if took > time.Second {
		t.Errorf("took %v with a 400 ms budget", took)
	}
	if err != nil || s.Source != "guess" {
		t.Errorf("slow server = %+v, %v; want the guess (the domain has a mail server)", s, err)
	}
	// No MX and a slow server: still ends in time, with not found.
	start = time.Now()
	if _, err := d.Discover(context.Background(), "jelle@slow2.example"); !errors.Is(err, ErrNotFound) || time.Since(start) > time.Second {
		t.Errorf("slow, no MX: %v after %v", err, time.Since(start))
	}
}

func TestPrivateAutoconfigIsNotFollowed(t *testing.T) {
	w := newWorld(t)
	w.paths["/family.example/autoconfig"] = xmlHandler
	// The default client has no allow for loopback: the provider's autoconfig on a private address finds nothing.
	d := New(netguard.NewClient(netguard.Options{Timeout: 2 * time.Second}), Options{
		Resolver: resolver{mx: map[string][]string{}},
		URLs:     URLs{WellKnownJMAP: w.srv.URL + "/{domain}/jmap", Autoconfig: w.srv.URL + "/{domain}/autoconfig", AutoconfigWellKnown: w.srv.URL + "/x", ISPDB: w.srv.URL + "/y"},
	})
	if _, err := d.Discover(context.Background(), "jelle@family.example"); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	if w.hits.Load() != 0 {
		t.Errorf("a private address was contacted %d times", w.hits.Load())
	}
}

func TestBaseDomain(t *testing.T) {
	for host, want := range map[string]string{
		"mx1.mail.kpnmail.nl": "kpnmail.nl", "mail.example.co.uk": "example.co.uk", "example.org": "example.org", "localhost": "",
	} {
		if got := baseDomain(host); got != want {
			t.Errorf("baseDomain(%q) = %q, want %q", host, got, want)
		}
	}
}

func TestParseAutoconfigNeedsIMAP(t *testing.T) {
	if _, err := parseAutoconfig([]byte(`<clientConfig><emailProvider><incomingServer type="pop3"><hostname>p</hostname></incomingServer></emailProvider></clientConfig>`), "a@b.example"); err == nil {
		t.Error("an autoconfig with only POP3 was accepted")
	}
	if _, err := parseAutoconfig([]byte("not xml"), "a@b.example"); err == nil {
		t.Error("garbage was accepted")
	}
	s, err := parseAutoconfig([]byte(xmlConfig), "jelle@family.example")
	if err != nil || fmt.Sprint(s.IMAP.Port) != "993" {
		t.Errorf("parse = %+v, %v", s, err)
	}
}
