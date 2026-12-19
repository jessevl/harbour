// @file lookup_test.go
// @description Tests the lookup against an httptest server that answers for every host (the client dials it whatever
// the name) and a fake resolver: BIMI first, then the page's icons, the well-known paths, the refusals (small, too
// large, not a picture), and that the production client refuses a private address. Nothing reaches the internet.
package logos

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"harbour/internal/netguard"
)

// site is a fake internet: one TLS server whose handler sees the host asked for.
type site struct {
	srv   *httptest.Server
	hits  atomic.Int32
	paths map[string]func(w http.ResponseWriter) // "host/path" -> answer
}

func newSite(t *testing.T) *site {
	t.Helper()
	s := &site{paths: map[string]func(http.ResponseWriter){}}
	s.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.hits.Add(1)
		if r.Header.Get("Referer") != "" || r.Header.Get("Cookie") != "" {
			t.Errorf("no Referer or cookies: %v", r.Header)
		}
		if h, ok := s.paths[r.Host+r.URL.Path]; ok {
			h(w)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *site) serve(hostPath, typ string, body []byte) {
	s.paths[hostPath] = func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", typ)
		_, _ = w.Write(body)
	}
}

// finder dials the fake site for every host and answers TXT questions from records.
func (s *site) finder(records map[string][]string) *Finder {
	tr := s.srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // the test server's certificate names no real host
	addr := s.srv.Listener.Addr().String()
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}
	return &Finder{
		Client: &http.Client{Transport: tr},
		LookupTXT: func(_ context.Context, name string) ([]string, error) {
			if r, ok := records[name]; ok {
				return r, nil
			}
			return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
		},
	}
}

func TestLookupPrefersBIMI(t *testing.T) {
	s := newSite(t)
	s.serve("bimi.bol.com/logo.svg", "image/svg+xml", []byte(svgLogo))
	s.serve("bol.com/apple-touch-icon.png", "image/png", pngOf(t, 180))
	f := s.finder(map[string][]string{"default._bimi.bol.com": {"v=BIMI1; l=https://bimi.bol.com/logo.svg;"}})
	l, err := f.Find(context.Background(), "bol.com")
	if err != nil || l.Type != "image/svg+xml" {
		t.Fatalf("BIMI logo expected, got %q %v", l.Type, err)
	}
}

func TestLookupBIMISizeAndKind(t *testing.T) {
	s := newSite(t)
	big := []byte(`<svg xmlns="http://www.w3.org/2000/svg">` + strings.Repeat(" ", maxSVG) + `</svg>`)
	s.serve("bimi.big.com/logo.svg", "image/svg+xml", big)
	s.serve("bimi.html.com/logo.svg", "image/svg+xml", []byte("<html><script>x</script></html>"))
	f := s.finder(map[string][]string{
		"default._bimi.big.com":  {"v=BIMI1; l=https://bimi.big.com/logo.svg"},
		"default._bimi.html.com": {"v=BIMI1; l=https://bimi.html.com/logo.svg"},
	})
	for _, d := range []string{"big.com", "html.com"} {
		if _, err := f.Find(context.Background(), d); !errors.Is(err, ErrNoLogo) {
			t.Errorf("%s: an SVG over 32 KB or a page posing as one is no logo, got %v", d, err)
		}
	}
}

func TestLookupPageIcons(t *testing.T) {
	s := newSite(t)
	// The bare domain answers nothing; www. names a small icon and a large one.
	s.serve("www.ah.nl/", "text/html; charset=utf-8", []byte(`<html><head><link rel="icon" href="/i16.png" sizes="16x16"><link rel="icon" href="/i192.png" sizes="192x192"></head></html>`))
	s.serve("www.ah.nl/i192.png", "image/png", pngOf(t, 192))
	s.serve("www.ah.nl/i16.png", "image/png", pngOf(t, 16))
	l, err := s.finder(nil).Find(context.Background(), "ah.nl")
	if err != nil || l.Type != "image/png" {
		t.Fatalf("page icon expected, got %v", err)
	}
	if w, _ := Size(l.Data, l.Type); w != 192 {
		t.Errorf("the largest icon wins, got %d px", w)
	}
}

func TestLookupIconClaimingToBeLargeIsChecked(t *testing.T) {
	s := newSite(t)
	s.serve("liar.com/", "text/html", []byte(`<link rel="icon" href="/big.png" sizes="512x512">`))
	s.serve("liar.com/big.png", "image/png", pngOf(t, 16))
	s.serve("liar.com/favicon.ico", "image/x-icon", icoOf(16, 32))
	if _, err := s.finder(nil).Find(context.Background(), "liar.com"); !errors.Is(err, ErrNoLogo) {
		t.Fatalf("a 16 px picture is no logo whatever the page says, got %v", err)
	}
}

func TestLookupWellKnownPaths(t *testing.T) {
	s := newSite(t)
	s.serve("touch.com/", "text/html", []byte(`<html><head><title>x</title></head></html>`))
	s.serve("touch.com/apple-touch-icon.png", "image/png", pngOf(t, 120))
	if l, err := s.finder(nil).Find(context.Background(), "touch.com"); err != nil || l.Type != "image/png" {
		t.Fatalf("apple-touch-icon expected, got %v", err)
	}

	s.serve("ico.com/favicon.ico", "image/vnd.microsoft.icon", icoOf(16, 48))
	if l, err := s.finder(nil).Find(context.Background(), "ico.com"); err != nil || l.Type != "image/x-icon" {
		t.Fatalf("a favicon with a 48 px image is enough, got %v", err)
	}
	s.serve("tiny.com/favicon.ico", "image/x-icon", icoOf(16, 32))
	if _, err := s.finder(nil).Find(context.Background(), "tiny.com"); !errors.Is(err, ErrNoLogo) {
		t.Fatalf("a 32 px favicon is no logo, got %v", err)
	}
}

func TestLookupRefusesNonPictures(t *testing.T) {
	s := newSite(t)
	s.serve("evil.com/apple-touch-icon.png", "image/png", []byte("<html><script>alert(1)</script></html>"))
	s.serve("evil.com/favicon.ico", "image/x-icon", append(pngOf(t, 64), make([]byte, maxRaster)...))
	if _, err := s.finder(nil).Find(context.Background(), "evil.com"); !errors.Is(err, ErrNoLogo) && !errors.Is(err, netguard.ErrTooLarge) {
		t.Fatalf("HTML posing as a PNG and a picture over the cap are refused, got %v", err)
	}
}

func TestLookupAsksNothingForReservedOrPersonal(t *testing.T) {
	s := newSite(t)
	f := s.finder(nil)
	for _, d := range []string{"rozenhoek.example", "nas.lan", "gmail.com", "news.bol.com", "127.0.0.1"} {
		if _, err := f.Find(context.Background(), d); !errors.Is(err, ErrNoLogo) {
			t.Errorf("%s: %v", d, err)
		}
	}
	if n := s.hits.Load(); n != 0 {
		t.Errorf("%d requests made for names that are never asked about", n)
	}
}

func TestProductionClientRefusesPrivateAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(svgLogo))
	}))
	defer srv.Close()
	f := NewFinder()
	f.LookupTXT = func(context.Context, string) ([]string, error) {
		return []string{"v=BIMI1; l=" + strings.Replace(srv.URL, "http://", "https://", 1) + "/logo.svg"}, nil
	}
	if _, err := f.get(context.Background(), srv.URL+"/logo.svg", maxSVG); !errors.Is(err, netguard.ErrBlocked) {
		t.Fatalf("a loopback address must be refused by netguard, got %v", err)
	}
	if _, err := f.bimi(context.Background(), "bol.com"); err == nil {
		t.Fatal("a BIMI record pointing at a private address gives no logo")
	}
}
