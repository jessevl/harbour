// @file read_routes_test.go
// @description HTTP tests of reading against the in-memory provider and an httptest image server: the body answer (document, CSP, images blocked, attachments, height), the image proxy (forged and expired tokens, a sender not allowed, an allowed one fetched without cookies or Referer, redirects, SVG, a 5 MiB cap, a non-image, a private address refused), cid: images, attachment downloads, thread attachment lists, \Seen with and without peek, and reading again after the cache was emptied.
package mail_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/mail"
	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/memsrc"
	"harbour/internal/netguard"
	"harbour/internal/testutil"
)

type seenRequest struct{ path, cookie, referer string }

type readEnv struct {
	t      *testing.T
	srv    *testutil.Server
	svc    *mail.Service
	box    *memsrc.Box
	img    *httptest.Server
	png    []byte
	jelle  string
	mila   string
	tokens map[string]string

	mu   sync.Mutex
	seen []seenRequest
}

func (r *readEnv) requests() []seenRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]seenRequest(nil), r.seen...)
}

func testPNG() []byte {
	im := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	im.Set(0, 0, color.NRGBA{R: 200, A: 255})
	var b bytes.Buffer
	_ = png.Encode(&b, im)
	return b.Bytes()
}

const subjectNews = "S-newsletter"

// newReadEnv builds an app with Jelle's account holding: a newsletter with remote images, a message with
// attachments, a message with an inline cid image. allowLoopback lets the proxy reach the httptest server.
func newReadEnv(t *testing.T, allowLoopback bool) *readEnv {
	t.Helper()
	r := &readEnv{t: t, box: memsrc.New("jelle@mail.test", "pw1"), png: testPNG(), tokens: map[string]string{}}
	mux := http.NewServeMux()
	record := func(w http.ResponseWriter, q *http.Request) {
		r.mu.Lock()
		r.seen = append(r.seen, seenRequest{q.URL.Path, q.Header.Get("Cookie"), q.Header.Get("Referer")})
		r.mu.Unlock()
	}
	mux.HandleFunc("/ok.png", func(w http.ResponseWriter, q *http.Request) { record(w, q); w.Write(r.png) })
	mux.HandleFunc("/redir.png", func(w http.ResponseWriter, q *http.Request) {
		record(w, q)
		http.Redirect(w, q, "/ok.png", http.StatusFound)
	})
	mux.HandleFunc("/vector.svg", func(w http.ResponseWriter, q *http.Request) {
		record(w, q)
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"></svg>`))
	})
	mux.HandleFunc("/big.png", func(w http.ResponseWriter, q *http.Request) {
		record(w, q)
		w.Write(append(append([]byte{}, r.png...), make([]byte, 5<<20+10)...))
	})
	mux.HandleFunc("/page.png", func(w http.ResponseWriter, q *http.Request) {
		record(w, q)
		w.Write([]byte("<html>not an image</html>"))
	})
	r.img = httptest.NewServer(mux)
	t.Cleanup(r.img.Close)

	deps := mail.Deps{Dial: memsrc.Dialers(r.box), Config: mail.Config{Poll: time.Hour}}
	if allowLoopback {
		deps.ImageClient = netguard.NewClient(netguard.Options{Timeout: 5 * time.Second, AllowHosts: []string{"127.0.0.1"}})
	}
	r.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		r.svc = mail.New(app, deps)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			mail.RegisterRoutes(se.Router, r.svc)
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, r.srv.App)
	jelle := testutil.CreateAdmin(t, r.srv.App, "jelle@example.com")
	mila := testutil.CreateAdult(t, r.srv.App, "mila@example.com")
	r.jelle, r.mila = jelle.Id, mila.Id
	r.tokens["jelle"], r.tokens["mila"] = testutil.Token(t, jelle), testutil.Token(t, mila)

	date := time.Now().Format(time.RFC1123Z)
	head := func(from, subject, id, ctype string) string {
		return fmt.Sprintf("From: <%s>\r\nTo: <jelle@mail.test>\r\nSubject: %s\r\nMessage-ID: <%s>\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: %s\r\n\r\n", from, subject, id, date, ctype)
	}
	base := r.img.URL
	news := head("news@x.test", subjectNews, "n1@x.test", "text/html; charset=utf-8") +
		`<p>MARKER-NEWS</p><img src="` + base + `/ok.png" width="200" height="100"><img src="` + base + `/redir.png"><img src="` + base + `/vector.svg">` +
		`<img src="` + base + `/big.png"><img src="` + base + `/page.png"><img src="http://169.254.169.254/latest/meta-data/x.png"><img src="` + base + `/ok.png?track=1" width="1" height="1">` + "\r\n"
	atts := head("koos@x.test", "S-attachments", "a1@x.test", `multipart/mixed; boundary="att"`) +
		"--att\r\nContent-Type: text/plain\r\n\r\nMARKER-ATT body\r\n" +
		"--att\r\nContent-Type: application/pdf; name=\"plan.pdf\"\r\nContent-Disposition: attachment; filename=\"‮fdp.exe\"\r\nContent-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString([]byte("%PDF-fake")) + "\r\n" +
		"--att\r\nContent-Type: text/html; name=\"page.html\"\r\nContent-Disposition: attachment; filename=\"page.html\"\r\n\r\n<script>alert(1)</script>\r\n--att--\r\n"
	cid := head("koos@x.test", "S-cid", "c1@x.test", `multipart/related; boundary="rel"`) +
		"--rel\r\nContent-Type: text/html\r\n\r\n<p>MARKER-CID</p><img src=\"cid:logo@x.test\">\r\n" +
		"--rel\r\nContent-Type: image/png\r\nContent-ID: <logo@x.test>\r\nContent-Disposition: inline\r\nContent-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString(r.png) + "\r\n--rel--\r\n"
	part := func(typ, name, data string) string {
		return "--ty\r\nContent-Type: " + typ + "; name=\"" + name + "\"\r\nContent-Disposition: attachment; filename=\"" + name + "\"\r\nContent-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString([]byte(data)) + "\r\n"
	}
	// S-types: parts 2 to 8 are the cases of TestAttachmentInlineOnlyForImagesAndPDF; the written type is never the truth.
	types := head("koos@x.test", "S-types", "t1@x.test", `multipart/mixed; boundary="ty"`) +
		"--ty\r\nContent-Type: text/plain\r\n\r\nbody\r\n" +
		part("image/png", "a.png", string(r.png)) +
		part("image/jpeg", "b.jpg", "\xff\xd8\xff\xe0jpegdata") +
		part("application/pdf", "c.pdf", "%PDF-1.7 fake") +
		part("image/svg+xml", "d.svg", `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"></svg>`) +
		part("text/html", "e.html", "<script>alert(1)</script>") +
		part("image/png", "f.png", "<html><script>alert(1)</script></html>") +
		part("text/plain", "g.txt", string(r.png)) +
		"--ty--\r\n"
	for _, m := range []string{news, atts, cid, types} {
		r.box.Deliver("INBOX", []byte(m), mailsrc.Flags{})
	}
	sup, err := r.svc.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.svc.FlushAndClose)
	t.Cleanup(sup.Stop)
	rec := r.srv.Do(testutil.Request{Method: "POST", URL: "/api/mail/accounts", Token: r.tokens["jelle"],
		Body: `{"address":"jelle@mail.test","password":"pw1","protocol":"imap","imap":{"host":"memsrc","port":993,"security":"tls"},"smtp":{"host":"memsrc","port":465,"security":"tls"}}`})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create account: %d %s", rec.Code, rec.Body.String())
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		// Until the first sync ends it fetches bodies ahead, and would fill a cache a test has just emptied.
		var n, synced int
		_ = r.srv.App.DB().NewQuery("SELECT COUNT(*) FROM mail_threads").Row(&n)
		_ = r.srv.App.DB().NewQuery("SELECT COUNT(*) FROM mail_accounts WHERE lastSyncAt != ''").Row(&synced)
		if n == 4 && synced == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("index not ready: %d threads, %d accounts synced", n, synced)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return r
}

func (r *readEnv) msg(subject string) *core.Record {
	m, err := r.srv.App.FindFirstRecordByFilter("mail_messages", "subject = {:s}", map[string]any{"s": subject})
	if err != nil {
		r.t.Fatal(err)
	}
	return m
}

func (r *readEnv) get(method, path, who, body string) *httptest.ResponseRecorder {
	return r.srv.Do(testutil.Request{Method: method, URL: path, Token: r.tokens[who], Body: body})
}

var imgSrcRe = regexp.MustCompile(`/api/mail/img/[A-Za-z0-9_.\-]+`)

// body fetches a body (peek) and returns its decoded answer and the image URLs in the document, in order.
func (r *readEnv) body(subject, who string, query string) (map[string]any, []string) {
	r.t.Helper()
	rec := r.get("GET", "/api/mail/messages/"+r.msg(subject).Id+"/body"+query, who, "")
	if rec.Code != 200 {
		r.t.Fatalf("body %s: %d %s", subject, rec.Code, rec.Body.String())
	}
	v := decode(r.t, rec.Body.String())
	doc, _ := v["html"].(string)
	body := doc[strings.Index(doc, "<body>"):]
	return v, imgSrcRe.FindAllString(body, -1)
}

func isBlank(t *testing.T, rec *httptest.ResponseRecorder, what string) {
	t.Helper()
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" {
		t.Errorf("%s: %d %s", what, rec.Code, rec.Header().Get("Content-Type"))
		return
	}
	im, err := png.Decode(bytes.NewReader(rec.Body.Bytes()))
	if err != nil || im.Bounds().Dx() != 1 || im.Bounds().Dy() != 1 {
		t.Errorf("%s: not the blank 1x1 PNG (%v)", what, err)
		return
	}
	if _, _, _, a := im.At(0, 0).RGBA(); a != 0 {
		t.Errorf("%s: the blank is not transparent", what)
	}
}

func TestBodyAnswerAndImageProxy(t *testing.T) {
	r := newReadEnv(t, true)
	v, urls := r.body(subjectNews, "jelle", "?peek=1")
	for _, k := range []string{"id", "format", "html", "text", "quoted", "images", "trackers", "attachments", "calendar", "cached", "height"} {
		if _, ok := v[k]; !ok {
			t.Errorf("body answer lacks %q", k)
		}
	}
	doc := html.UnescapeString(v["html"].(string))
	if v["format"] != "html" || !strings.HasPrefix(doc, "<!doctype html>") || !strings.Contains(doc, "Content-Security-Policy") ||
		!strings.Contains(doc, "/api/mail/img/ data:; style-src 'unsafe-inline'; font-src ") || !strings.Contains(doc, "base-uri 'none'; form-action 'none'") {
		t.Errorf("document: %.600s", doc)
	}
	mrec := r.get("GET", "/api/mail/measure.js", "", "")
	if mrec.Code != 200 || !strings.Contains(mrec.Header().Get("Content-Type"), "javascript") || !strings.Contains(mrec.Body.String(), "harbourMailHeight") {
		t.Errorf("measure.js: %d %s", mrec.Code, mrec.Body.String())
	}
	imgs := v["images"].(map[string]any)
	if imgs["remote"].(float64) != 6 || imgs["blocked"] != true || imgs["sender"] != "news@x.test" {
		t.Errorf("images = %v", imgs)
	}
	if tr := v["trackers"].(map[string]any); tr["pixels"].(float64) != 1 {
		t.Errorf("trackers = %v", tr)
	}
	if v["height"].(float64) < 120 || !strings.Contains(v["text"].(string), "MARKER-NEWS") {
		t.Errorf("height %v, text %v", v["height"], v["text"])
	}
	if len(urls) != 6 {
		t.Fatalf("%d image URLs in the document, want 6: %v", len(urls), urls)
	}
	// The sender is not allowed: a blank, and nothing was fetched.
	isBlank(t, r.get("GET", urls[0], "", ""), "image of a blocked sender")
	if n := len(r.requests()); n != 0 {
		t.Fatalf("%d fetches for a blocked sender", n)
	}
	// Allow, and the image is fetched with no cookie and no Referer.
	if rec := r.get("PUT", "/api/mail/senders/News@X.test", "jelle", `{"images":true}`); rec.Code != 200 {
		t.Fatalf("allow sender: %d %s", rec.Code, rec.Body.String())
	}
	v, urls = r.body(subjectNews, "jelle", "?peek=1")
	if v["images"].(map[string]any)["blocked"] != false {
		t.Errorf("images still blocked: %v", v["images"])
	}
	rec := r.get("GET", urls[0], "", "")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), r.png) {
		t.Fatalf("allowed image: %d %s %d bytes", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "private, max-age=3600" {
		t.Errorf("Cache-Control = %q", cc)
	}
	rec = r.get("GET", urls[1], "", "") // a redirect to the first image
	if !bytes.Equal(rec.Body.Bytes(), r.png) {
		t.Errorf("redirected image: %d %d bytes", rec.Code, rec.Body.Len())
	}
	for _, q := range r.requests() {
		if q.cookie != "" || q.referer != "" {
			t.Errorf("request to %s carried cookie %q referer %q", q.path, q.cookie, q.referer)
		}
	}
	isBlank(t, r.get("GET", urls[2], "", ""), "SVG")
	isBlank(t, r.get("GET", urls[3], "", ""), "an image over 5 MiB")
	isBlank(t, r.get("GET", urls[4], "", ""), "a page named .png")
	isBlank(t, r.get("GET", urls[5], "", ""), "a private address")
	// Tokens: tampered, expired, and for someone who cannot read the message.
	tok := strings.TrimPrefix(urls[0], "/api/mail/img/")
	isBlank(t, r.get("GET", "/api/mail/img/"+tok[:len(tok)-2]+"AA", "", ""), "a tampered token")
	isBlank(t, r.get("GET", "/api/mail/img/"+r.svc.SignImgForTest(r.jelle, r.msg(subjectNews).Id, 0, "", time.Now().Add(-time.Minute)), "", ""), "an expired token")
	isBlank(t, r.get("GET", "/api/mail/img/"+r.svc.SignImgForTest(r.mila, r.msg(subjectNews).Id, 0, "", time.Now().Add(time.Hour)), "", ""), "a token of someone who cannot read the message")
	isBlank(t, r.get("GET", "/api/mail/img/"+r.svc.SignImgForTest(r.jelle, r.msg(subjectNews).Id, 99, "", time.Now().Add(time.Hour)), "", ""), "an image index that does not exist")
	// Block again.
	if rec := r.get("PUT", "/api/mail/senders/news@x.test", "jelle", `{"images":false}`); rec.Code != 200 {
		t.Fatalf("block sender: %d", rec.Code)
	}
	isBlank(t, r.get("GET", urls[0], "", ""), "an image after blocking again")
	if rec := r.get("PUT", "/api/mail/senders/not-an-address", "jelle", `{"images":true}`); rec.Code != 400 {
		t.Errorf("bad address = %d", rec.Code)
	}
	if rec := r.get("PUT", "/api/mail/senders/a@b.test", "jelle", `{}`); rec.Code != 400 {
		t.Errorf("missing images = %d", rec.Code)
	}
}

func TestPrivateAddressesAreRefusedByDefault(t *testing.T) {
	r := newReadEnv(t, false)
	if rec := r.get("PUT", "/api/mail/senders/news@x.test", "jelle", `{"images":true}`); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	_, urls := r.body(subjectNews, "jelle", "?peek=1")
	isBlank(t, r.get("GET", urls[0], "", ""), "an allowed sender's image on a loopback address")
	if n := len(r.requests()); n != 0 {
		t.Errorf("the proxy reached a private address %d times", n)
	}
}

func TestInlineCIDImageIsServedThroughTheProxy(t *testing.T) {
	r := newReadEnv(t, true)
	v, urls := r.body("S-cid", "jelle", "?peek=1")
	if len(urls) != 1 || strings.Contains(v["html"].(string), "cid:") {
		t.Fatalf("urls %v in %.400s", urls, v["html"])
	}
	// No allowance is needed for a part of the message itself.
	rec := r.get("GET", urls[0], "", "")
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), r.png) || rec.Header().Get("Content-Type") != "image/png" {
		t.Errorf("cid image: %d %s %d bytes", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}
	atts := v["attachments"].([]any)
	if len(atts) != 1 || atts[0].(map[string]any)["inline"] != true {
		t.Errorf("attachments = %v", atts)
	}
}

func TestAttachmentDownloadsAndThreadLists(t *testing.T) {
	r := newReadEnv(t, true)
	m := r.msg("S-attachments")
	v, _ := r.body("S-attachments", "jelle", "?peek=1")
	atts := v["attachments"].([]any)
	if len(atts) != 2 {
		t.Fatalf("attachments = %v", atts)
	}
	first := atts[0].(map[string]any)
	if first["part"] != "2" || first["name"] != "fdp.exe" || first["type"] != "application/pdf" || first["size"].(float64) != 9 || first["inline"] != false {
		t.Errorf("first attachment = %v", first)
	}
	rec := r.get("GET", "/api/mail/messages/"+m.Id+"/attachments/2", "jelle", "")
	if rec.Code != 200 || rec.Body.String() != "%PDF-fake" {
		t.Fatalf("download: %d %q", rec.Code, rec.Body.String())
	}
	h := rec.Header()
	if !strings.HasPrefix(h.Get("Content-Disposition"), "attachment;") || strings.Contains(h.Get("Content-Disposition"), "‮") ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") != "sandbox" || h.Get("Content-Type") != "application/pdf" {
		t.Errorf("headers = %v", h)
	}
	rec = r.get("GET", "/api/mail/messages/"+m.Id+"/attachments/3", "jelle", "")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment;") {
		t.Errorf("an HTML attachment: %d %v", rec.Code, rec.Header())
	}
	for _, part := range []string{"9", "2.1", "0", "x"} {
		if rec := r.get("GET", "/api/mail/messages/"+m.Id+"/attachments/"+part, "jelle", ""); rec.Code != 404 {
			t.Errorf("part %s = %d, want 404", part, rec.Code)
		}
	}
	if rec := r.get("GET", "/api/mail/messages/nope/attachments/2", "jelle", ""); rec.Code != 404 {
		t.Errorf("unknown message = %d", rec.Code)
	}
	// The thread answer lists them.
	rec = r.get("GET", "/api/mail/threads/"+m.GetString("thread"), "jelle", "")
	msgs := decode(t, rec.Body.String())["messages"].([]any)
	if got := msgs[0].(map[string]any)["attachments"].([]any); len(got) != 2 {
		t.Errorf("thread message attachments = %v", got)
	}
}

func TestSeenAtTheProviderOnReadNotOnPeek(t *testing.T) {
	r := newReadEnv(t, true)
	m := r.msg("S-attachments")
	seen := func() bool {
		f, _ := r.box.Flags("INBOX", m.GetString("providerId"))
		return f.Seen
	}
	r.body("S-attachments", "jelle", "?peek=1")
	if seen() {
		t.Fatal("peek set Seen")
	}
	r.body("S-attachments", "jelle", "")
	if !seen() {
		t.Error("a read did not set Seen at the provider")
	}
	if !r.msg("S-attachments").GetBool("seen") {
		t.Error("the index does not show it read")
	}
}

func TestReadingAgainAfterTheCacheIsEmptied(t *testing.T) {
	r := newReadEnv(t, true)
	r.body("S-attachments", "jelle", "?peek=1")
	if err := r.svc.Cache().Empty(); err != nil {
		t.Fatal(err)
	}
	v, _ := r.body("S-attachments", "jelle", "?peek=1")
	if v["cached"] != false || !strings.Contains(v["text"].(string), "MARKER-ATT") {
		t.Errorf("cached %v text %v", v["cached"], v["text"])
	}
	v, _ = r.body("S-attachments", "jelle", "?peek=1")
	if v["cached"] != true {
		t.Error("the fetched body was not cached")
	}
}

func TestImageProxyLimitsEachUserToFiftyASecond(t *testing.T) {
	r := newReadEnv(t, true)
	tok := "/api/mail/img/" + r.svc.SignImgForTest(r.jelle, r.msg(subjectNews).Id, 0, "", time.Now().Add(time.Hour))
	other := "/api/mail/img/" + r.svc.SignImgForTest(r.mila, r.msg(subjectNews).Id, 0, "", time.Now().Add(time.Hour))
	limited := 0
	for i := 0; i < 130; i++ {
		if rec := r.get("GET", tok, "", ""); rec.Code == http.StatusTooManyRequests {
			limited++
			if rec.Header().Get("Retry-After") == "" {
				t.Fatal("429 without Retry-After")
			}
		}
	}
	if limited < 30 {
		t.Errorf("only %d of 130 requests were limited", limited)
	}
	if rec := r.get("GET", other, "", ""); rec.Code != 200 {
		t.Errorf("another user's image = %d, want 200", rec.Code)
	}
}

// TestAttachmentInlineOnlyForImagesAndPDF checks the attachment route: inline needs ?inline=1 and
// bytes that sniff as a raster image or a PDF; the type written in the mail decides nothing.
func TestAttachmentInlineOnlyForImagesAndPDF(t *testing.T) {
	r := newReadEnv(t, true)
	m := r.msg("S-types")
	cases := []struct {
		part, inline, typ, disp string
	}{
		{"2", "1", "image/png", "inline"},
		{"3", "1", "image/jpeg", "inline"},
		{"4", "1", "application/pdf", "inline"},
		{"5", "1", "application/octet-stream", "attachment"}, // SVG is always a download
		{"6", "1", "application/octet-stream", "attachment"}, // HTML
		{"7", "1", "image/png", "attachment"},                // says PNG, is HTML: no sniff match, so a download
		{"8", "1", "image/png", "inline"},                    // says text, is a PNG: shown with the sniffed type, never the written one
		{"2", "", "image/png", "attachment"},                 // no ask, no inline
		{"4", "", "application/pdf", "attachment"},
		{"4", "0", "application/pdf", "attachment"},
	}
	for _, c := range cases {
		url := "/api/mail/messages/" + m.Id + "/attachments/" + c.part
		if c.inline != "" {
			url += "?inline=" + c.inline
		}
		rec := r.get("GET", url, "jelle", "")
		h := rec.Header()
		if rec.Code != 200 {
			t.Errorf("part %s inline=%q: %d", c.part, c.inline, rec.Code)
			continue
		}
		if h.Get("Content-Type") != c.typ || !strings.HasPrefix(h.Get("Content-Disposition"), c.disp+";") {
			t.Errorf("part %s inline=%q: type %q disposition %q, want %q %q", c.part, c.inline, h.Get("Content-Type"), h.Get("Content-Disposition"), c.typ, c.disp)
		}
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") != "sandbox" || h.Get("Cache-Control") != "private, no-store" {
			t.Errorf("part %s inline=%q: headers %v", c.part, c.inline, h)
		}
	}
}

func TestAttachmentInlineKeepsVisibility(t *testing.T) {
	r := newReadEnv(t, true)
	m := r.msg("S-types")
	url := "/api/mail/messages/" + m.Id + "/attachments/2?inline=1"
	if rec := r.get("GET", url, "mila", ""); rec.Code != 404 {
		t.Errorf("another person's mail inline = %d, want 404", rec.Code)
	}
	if rec := r.srv.Do(testutil.Request{Method: "GET", URL: url}); rec.Code != 401 && rec.Code != 403 {
		t.Errorf("no sign-in = %d", rec.Code)
	}
}
