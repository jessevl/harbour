// @file logo_routes_test.go
// @description HTTP tests of sender colours and logos: the participants of a row carry a hue for everyone and
// `org` only for an organisation; GET /api/mail/logo/{domain} answers an adult the logo of an organisation that writes
// to them, as an inert image, and 404 for anything else (another adult's sender, a personal provider, the household's
// own domain, a malformed name), with no lookup for those; a kid is refused and an anonymous caller must sign in.
package mail_test

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/logos"
	"harbour/internal/mail"
	"harbour/internal/testutil"
)

func testRequest(url, token string) testutil.Request {
	return testutil.Request{Method: "GET", URL: url, Token: token}
}

const testSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><rect width="8" height="8"/></svg>`

type askedLog struct {
	mu   sync.Mutex
	list []string
}

func (a *askedLog) add(d string) { a.mu.Lock(); a.list = append(a.list, d); a.mu.Unlock() }
func (a *askedLog) all() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.list...)
}

func newLogoMX(t *testing.T) (*mx, *askedLog) {
	asked := &askedLog{}
	m := newMX(t, mxOpt{
		deps: func(app core.App, d *mail.Deps) {
			d.Logos = logos.New(logos.Options{DataDir: app.DataDir(), Lookup: func(_ context.Context, domain string) (logos.Logo, error) {
				asked.add(domain)
				if domain == "bol.com" {
					return logos.Logo{Data: []byte(testSVG)}, nil
				}
				return logos.Logo{}, logos.ErrNoLogo
			}})
		},
		personal: [][]byte{
			raw("news@mail.bol.com", "S-bol news", "b1@bol.com", pad),
			raw("orders@bol.com", "S-bol order", "b2@bol.com", pad),
			raw("nobody.sample.test@gmail.com", "S-gmail", "g1@gmail.com", pad),
			raw("buurman@mail.test", "S-own domain", "o1@mail.test", pad),
		},
	})
	return m, asked
}

func TestSenderColoursAndOrganisations(t *testing.T) {
	m, _ := newLogoMX(t)
	code, out := m.do("GET", "/api/mail/boxes/inbox?limit=50", "jelle", "")
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, out)
	}
	var page struct {
		Threads []mail.ThreadView `json:"threads"`
	}
	if err := json.Unmarshal([]byte(out), &page); err != nil {
		t.Fatal(err)
	}
	by := map[string]mail.PersonRef{}
	for _, th := range page.Threads {
		for _, p := range th.Participants {
			by[p.Address] = p
		}
	}
	news, orders := by["news@mail.bol.com"], by["orders@bol.com"]
	if news.Org != "bol.com" || orders.Org != "bol.com" || news.Hue == nil || orders.Hue == nil || *news.Hue != *orders.Hue {
		t.Errorf("one organisation, one colour and one logo domain: %+v %+v", news, orders)
	}
	for _, a := range []string{"nobody.sample.test@gmail.com", "buurman@mail.test", "koos@x.test"} {
		p := by[a]
		if a == "koos@x.test" {
			if p.Org != "x.test" {
				t.Errorf("%s is an organisation domain: %+v", a, p)
			}
			continue
		}
		if p.Org != "" || p.Hue == nil || *p.Hue == "gray" {
			t.Errorf("%s is a person, coloured per address and without a logo: %+v", a, p)
		}
	}
	if len(page.Threads) == 0 {
		t.Fatal("no rows")
	}
}

func TestLogoRoute(t *testing.T) {
	m, asked := newLogoMX(t)
	rec := m.srv.Do(testRequest("/api/mail/logo/bol.com", m.tok["jelle"]))
	if rec.Code != http.StatusOK || rec.Body.String() != testSVG {
		t.Fatalf("Jelle: %d %s", rec.Code, rec.Body.String())
	}
	h := rec.Header()
	if h.Get("Content-Type") != "image/svg+xml" || h.Get("X-Content-Type-Options") != "nosniff" ||
		h.Get("Content-Security-Policy") != "default-src 'none'; style-src 'unsafe-inline'; sandbox" || h.Get("Cache-Control") != "private, max-age=86400" {
		t.Errorf("headers: %v", h)
	}

	for _, c := range []struct {
		who, domain string
		status      int
	}{
		{"mila", "bol.com", http.StatusNotFound},    // writes to Jelle, not to her
		{"jelle", "gmail.com", http.StatusNotFound}, // a personal provider
		{"jelle", "mail.test", http.StatusNotFound}, // the household's own domain
		{"jelle", "x.test", http.StatusNotFound},    // looked up, nothing found
		{"jelle", "news.bol.com", http.StatusNotFound},
		{"jelle", "BOL.com", http.StatusNotFound},
		{"jelle", "never-wrote.com", http.StatusNotFound},
		{"jelle", "bol..com", http.StatusNotFound},
		{"jelle", "bol.com%2F..%2Fx", http.StatusNotFound},
		{"nina", "bol.com", http.StatusForbidden},
		{"anonymous", "bol.com", http.StatusUnauthorized},
	} {
		if rec := m.srv.Do(testRequest("/api/mail/logo/"+c.domain, m.tok[c.who])); rec.Code != c.status {
			t.Errorf("%s asking for %s: %d, want %d", c.who, c.domain, rec.Code, c.status)
		}
	}
	got := asked.all()
	if len(got) != 2 || got[0] != "bol.com" || got[1] != "x.test" {
		t.Errorf("lookups %v, want bol.com then x.test only", got)
	}
}
