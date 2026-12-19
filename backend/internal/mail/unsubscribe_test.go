// @file unsubscribe_test.go
// @description Tests of one-click unsubscribe: the List-Unsubscribe parse vectors, the DKIM decision (valid and covering, unsigned, not covering List-Unsubscribe-Post, tampered, signed by another domain), the body answer's `unsubscribe`, the POST against an httptest list (form body, no cookie or Referer, no redirect followed, a private address refused, a 500 is a 502), a mailto link made into a draft, nothing called by reading, and the rate limit.
package mail_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"github.com/emersion/go-msgauth/dkim"

	"harbour/internal/mail"
	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/memsrc"
	"harbour/internal/netguard"
	"harbour/internal/testutil"
)

func TestParseListUnsubscribe(t *testing.T) {
	cases := []struct{ in, http, mailto string }{
		{"<https://x.test/u?id=1>", "https://x.test/u?id=1", ""},
		{"<mailto:unsub@x.test?subject=unsubscribe>, <https://x.test/u>", "https://x.test/u", "mailto:unsub@x.test?subject=unsubscribe"},
		{"<http://x.test/u>, <https://x.test/s>", "https://x.test/s", ""},
		{"<http://x.test/u>", "http://x.test/u", ""},
		{"(comment) <mailto:a@x.test>", "", "mailto:a@x.test"},
		{"<https://user:pw@x.test/u>", "", ""},
		{"<ftp://x.test/u>, <javascript:alert(1)>", "", ""},
		{"<https://x.test/a b>", "", ""},
		{"https://x.test/no-brackets", "", ""},
		{"", "", ""},
	}
	for _, c := range cases {
		h, m := mail.ParseListUnsubscribe(c.in)
		if h != c.http || m != c.mailto {
			t.Errorf("%q: got (%q, %q), want (%q, %q)", c.in, h, m, c.http, c.mailto)
		}
	}
}

func TestPublicDNSName(t *testing.T) {
	for name, want := range map[string]bool{
		"sel._domainkey.news.example.com": true, "a.b": true,
		"localhost": false, "nas.local": false, "10.0.0.1": false, "host.internal": false, "x": false, "a b.com": false, "169.254.169.254": false,
	} {
		if got := mail.PublicDNSName(name); got != want {
			t.Errorf("PublicDNSName(%q) = %v, want %v", name, got, want)
		}
	}
}

type unsubEnv struct {
	t      *testing.T
	srv    *testutil.Server
	svc    *mail.Service
	list   *httptest.Server
	token  string
	pub    string // the TXT record of the test key
	signer ed25519.PrivateKey

	mu    sync.Mutex
	calls []listCall
}

type listCall struct{ method, path, body, cookie, referer, ctype string }

func (u *unsubEnv) called() []listCall {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]listCall(nil), u.calls...)
}

const keyDomain = "news.test"

func caseOf(extra string) string {
	for _, l := range strings.Split(extra, "\r\n") {
		if v, ok := strings.CutPrefix(l, "X-Case: "); ok {
			return "S-" + v
		}
	}
	return "S-plain"
}

// signed makes a message from news@news.test, signed by domain d with the test key, covering headers.
func (u *unsubEnv) signed(d string, headers []string, extra string) []byte {
	subject := caseOf(extra)
	raw := "From: News <news@" + keyDomain + ">\r\nTo: <jelle@mail.test>\r\nSubject: " + subject + "\r\nMessage-ID: <" + subject + "@news.test>\r\nDate: " +
		time.Now().Format(time.RFC1123Z) + "\r\n" + extra + "MIME-Version: 1.0\r\nContent-Type: text/plain\r\n\r\nHello list\r\n"
	var out bytes.Buffer
	err := dkim.Sign(&out, strings.NewReader(raw), &dkim.SignOptions{Domain: d, Selector: "sel", Signer: u.signer, HeaderKeys: headers})
	if err != nil {
		u.t.Fatal(err)
	}
	return out.Bytes()
}

func newUnsubEnv(t *testing.T) *unsubEnv {
	t.Helper()
	u := &unsubEnv{t: t}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	u.signer = priv
	u.pub = "v=DKIM1; k=ed25519; p=" + base64.StdEncoding.EncodeToString(pub)
	mux := http.NewServeMux()
	mux.HandleFunc("/unsub", func(w http.ResponseWriter, q *http.Request) {
		b, _ := io.ReadAll(q.Body)
		u.mu.Lock()
		u.calls = append(u.calls, listCall{q.Method, q.URL.Path, string(b), q.Header.Get("Cookie"), q.Header.Get("Referer"), q.Header.Get("Content-Type")})
		u.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, q *http.Request) {
		u.mu.Lock()
		u.calls = append(u.calls, listCall{method: q.Method, path: q.URL.Path})
		u.mu.Unlock()
		http.Redirect(w, q, "/unsub", http.StatusFound)
	})
	mux.HandleFunc("/broken", func(w http.ResponseWriter, q *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	u.list = httptest.NewTLSServer(mux)
	t.Cleanup(u.list.Close)

	box := memsrc.New("jelle@mail.test", "pw1")
	lookup := func(_ context.Context, name string) ([]string, error) {
		if name == "sel._domainkey."+keyDomain || name == "sel._domainkey.other.test" {
			return []string{u.pub}, nil
		}
		return nil, fmt.Errorf("no such record %s", name)
	}
	// The test list is on 127.0.0.1 with a self-signed certificate: allow that address and trust the certificate, as
	// the image proxy tests do. The private address in S-private stays refused.
	client := u.list.Client()
	client.Transport.(*http.Transport).DialContext = netguard.NewDialer(netguard.Options{AllowHosts: []string{"127.0.0.1"}}).DialContext
	deps := mail.Deps{Dial: memsrc.Dialers(box), Config: mail.Config{Poll: time.Hour}, LookupTXT: lookup, UnsubscribeClient: client}
	u.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		u.svc = mail.New(app, deps)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			mail.RegisterRoutes(se.Router, u.svc)
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, u.srv.App)
	jelle := testutil.CreateAdmin(t, u.srv.App, "jelle@example.com")
	u.token = testutil.Token(t, jelle)

	link := u.list.URL
	both := []string{"From", "Subject", "List-Unsubscribe", "List-Unsubscribe-Post"}
	post := "List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n"
	lu := "List-Unsubscribe: <" + link + "/unsub?u=1>, <mailto:leave@news.test?subject=stop>\r\n" + post
	msgs := [][]byte{
		u.signed(keyDomain, both, lu+"X-Case: ok\r\n"),
		[]byte("From: News <news@" + keyDomain + ">\r\nTo: <jelle@mail.test>\r\nSubject: S-unsigned\r\nMessage-ID: <un@news.test>\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\n" + lu + "\r\nbody\r\n"),
		u.signed(keyDomain, []string{"From", "Subject", "List-Unsubscribe"}, lu+"X-Case: nopost\r\n"),
		u.signed("other.test", both, lu+"X-Case: foreign\r\n"),
		u.signed(keyDomain, both, "List-Unsubscribe: <"+link+"/redirect>\r\n"+post+"X-Case: redirect\r\n"),
		u.signed(keyDomain, both, "List-Unsubscribe: <https://10.0.0.5/unsub>\r\n"+post+"X-Case: private\r\n"),
		u.signed(keyDomain, both, "List-Unsubscribe: <"+link+"/broken>\r\n"+post+"X-Case: broken\r\n"),
		u.signed(keyDomain, []string{"From", "Subject"}, "List-Unsubscribe: <mailto:leave@news.test?subject=stop&body=bye>\r\nX-Case: mailto\r\n"),
		u.signed(keyDomain, []string{"From", "Subject"}, "X-Case: none\r\n"),
	}
	// The same as S-ok with the link changed after signing, under another subject so it is its own message.
	tampered := bytes.Replace(msgs[0], []byte("/unsub?u=1"), []byte("/unsub?u=2"), 1)
	tampered = bytes.ReplaceAll(tampered, []byte("S-ok"), []byte("S-tampered"))
	msgs = append(msgs, tampered)
	for _, m := range msgs {
		box.Deliver("INBOX", m, mailsrc.Flags{})
	}
	sup, err := u.svc.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(u.svc.FlushAndClose)
	t.Cleanup(sup.Stop)
	rec := u.srv.Do(testutil.Request{Method: "POST", URL: "/api/mail/accounts", Token: u.token,
		Body: `{"address":"jelle@mail.test","password":"pw1","protocol":"imap","imap":{"host":"memsrc","port":993,"security":"tls"},"smtp":{"host":"memsrc","port":465,"security":"tls"}}`})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create account: %d %s", rec.Code, rec.Body.String())
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		var n int
		_ = u.srv.App.DB().NewQuery("SELECT COUNT(*) FROM mail_threads").Row(&n)
		if n == len(msgs) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("index not ready: %d threads", n)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return u
}

func (u *unsubEnv) id(subject string) string {
	m, err := u.srv.App.FindFirstRecordByFilter("mail_messages", "subject = {:s}", map[string]any{"s": subject})
	if err != nil {
		u.t.Fatal(err)
	}
	return m.Id
}

func (u *unsubEnv) post(subject string) *httptest.ResponseRecorder {
	return u.srv.Do(testutil.Request{Method: "POST", URL: "/api/mail/messages/" + u.id(subject) + "/unsubscribe", Token: u.token})
}

func (u *unsubEnv) offer(subject string) map[string]any {
	u.t.Helper()
	rec := u.srv.Do(testutil.Request{Method: "GET", URL: "/api/mail/messages/" + u.id(subject) + "/body?peek=1", Token: u.token})
	if rec.Code != 200 {
		u.t.Fatalf("body %s: %d %s", subject, rec.Code, rec.Body.String())
	}
	un, _ := decode(u.t, rec.Body.String())["unsubscribe"].(map[string]any)
	return un
}

func TestUnsubscribeOffer(t *testing.T) {
	u := newUnsubEnv(t)
	for subject, want := range map[string]bool{
		"S-ok": true, "S-unsigned": false, "S-nopost": false, "S-foreign": false, "S-tampered": false,
	} {
		un := u.offer(subject)
		if un == nil {
			t.Errorf("%s: no offer", subject)
			continue
		}
		if un["oneClick"] != want {
			t.Errorf("%s: oneClick = %v, want %v", subject, un["oneClick"], want)
		}
		if !strings.HasPrefix(fmt.Sprint(un["http"]), u.list.URL) || !strings.HasPrefix(fmt.Sprint(un["mailto"]), "mailto:leave@news.test") {
			t.Errorf("%s: links %v", subject, un)
		}
	}
	if un := u.offer("S-none"); un != nil {
		t.Errorf("a message without the header offers %v", un)
	}
	if un := u.offer("S-mailto"); un == nil || un["oneClick"] != false || un["http"] != nil {
		t.Errorf("mailto only: %v", un)
	}
	if n := len(u.called()); n != 0 {
		t.Fatalf("reading made %d calls to the list", n)
	}
}

func TestUnsubscribeOneClick(t *testing.T) {
	u := newUnsubEnv(t)
	rec := u.post("S-ok")
	if rec.Code != 200 || decode(t, rec.Body.String())["done"] != true {
		t.Fatalf("one-click: %d %s", rec.Code, rec.Body.String())
	}
	calls := u.called()
	if len(calls) != 1 || calls[0].method != "POST" || calls[0].body != "List-Unsubscribe=One-Click" ||
		calls[0].ctype != "application/x-www-form-urlencoded" || calls[0].cookie != "" || calls[0].referer != "" {
		t.Fatalf("calls = %+v", calls)
	}
	// A message whose signature does not cover the headers is never called, whatever the client asks: it gets a draft.
	for _, s := range []string{"S-unsigned", "S-nopost", "S-foreign", "S-tampered"} {
		before := len(u.called())
		if rec := u.post(s); rec.Code != 201 || len(u.called()) != before {
			t.Errorf("%s: %d, calls %d -> %d", s, rec.Code, before, len(u.called()))
		}
	}
	// A redirect is not followed, a private address is refused, a failing list is a 502 with the reason.
	before := len(u.called())
	if rec = u.post("S-redirect"); rec.Code != 502 {
		t.Errorf("redirect: %d %s", rec.Code, rec.Body.String())
	}
	after := u.called()
	if len(after) != before+1 || after[len(after)-1].path != "/redirect" {
		t.Errorf("the redirect was followed: %+v", after[before:])
	}
	if rec = u.post("S-private"); rec.Code != 502 || !strings.Contains(rec.Body.String(), "not one Harbour may call") {
		t.Errorf("private address: %d %s", rec.Code, rec.Body.String())
	}
	if rec = u.post("S-broken"); rec.Code != 502 || !strings.Contains(rec.Body.String(), "answered 500") {
		t.Errorf("broken list: %d %s", rec.Code, rec.Body.String())
	}
	if rec = u.post("S-none"); rec.Code != 409 {
		t.Errorf("no offer: %d", rec.Code)
	}
	if rec = u.srv.Do(testutil.Request{Method: "POST", URL: "/api/mail/messages/" + u.id("S-ok") + "/unsubscribe"}); rec.Code != 401 && rec.Code != 403 {
		t.Errorf("anonymous: %d", rec.Code)
	}
}

func TestUnsubscribeMailtoDraft(t *testing.T) {
	u := newUnsubEnv(t)
	rec := u.post("S-mailto")
	if rec.Code != 201 {
		t.Fatalf("mailto: %d %s", rec.Code, rec.Body.String())
	}
	d := decode(t, rec.Body.String())
	to, _ := d["to"].([]any)
	if len(to) != 1 || to[0].(map[string]any)["address"] != "leave@news.test" || d["subject"] != "stop" ||
		!strings.Contains(d["body"].(map[string]any)["text"].(string), "bye") {
		t.Errorf("draft = %v", d)
	}
	if n := len(u.called()); n != 0 {
		t.Errorf("a mailto made %d calls", n)
	}
}

func TestUnsubscribeRateLimit(t *testing.T) {
	u := newUnsubEnv(t)
	var limited bool
	for i := 0; i < 12; i++ {
		if u.post("S-none").Code == http.StatusTooManyRequests {
			limited = true
		}
	}
	if !limited {
		t.Error("12 calls in a minute were all let through")
	}
}
