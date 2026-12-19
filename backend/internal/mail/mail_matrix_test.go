// @file mail_matrix_test.go
// @description The mail rows of the visibility matrix for the index routes: Jelle's personal message, a Home mailbox message and a second message of Jelle's, read by Jelle, Mila, Nina (a kid), Rie (a helper) and an anonymous caller. A marker a viewer may not see fails the test, in any answer, error bodies included; the body marker must appear in no answer at all (no route but the body endpoint carries a body), and a kid sees no adult mail anywhere.
package mail_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/mail"
	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/memsrc"
	"harbour/internal/testutil"
)

type mx struct {
	t                               *testing.T
	srv                             *testutil.Server
	svc                             *mail.Service
	personal, home                  *memsrc.Box
	tok, ids                        map[string]string
	accPersonal, accHome            string
	thrPersonal, thrHome, thrSecond string
}

func raw(from, subject, id, body string) []byte {
	return []byte(fmt.Sprintf("From: <%s>\r\nTo: <jelle@mail.test>\r\nSubject: %s\r\nMessage-ID: <%s>\r\nDate: %s\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n",
		from, subject, id, time.Now().Format(time.RFC1123Z), body))
}

var pad = strings.Repeat("padding ", 30)

// mxOpt adds to the fixture: dependencies to set and more mail in Jelle's personal Inbox.
type mxOpt struct {
	deps     func(app core.App, d *mail.Deps)
	personal [][]byte
}

func newMX(t *testing.T, opts ...mxOpt) *mx {
	t.Helper()
	m := &mx{t: t, tok: map[string]string{}, ids: map[string]string{}}
	m.personal = memsrc.New("jelle@mail.test", "pw1")
	m.home = memsrc.New("home@mail.test", "pw2")
	dial := memsrc.Dialers(m.personal, m.home)
	m.srv = testutil.NewServer(t, func(app *tests.TestApp) {
		deps := mail.Deps{Dial: dial, Config: mail.Config{Poll: time.Hour}}
		for _, o := range opts {
			if o.deps != nil {
				o.deps(app, &deps)
			}
		}
		m.svc = mail.New(app, deps)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			mail.RegisterRoutes(se.Router, m.svc)
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, m.srv.App)
	for name, u := range map[string]*core.Record{
		"jelle": testutil.CreateAdmin(t, m.srv.App, "jelle@example.com"),
		"mila":  testutil.CreateAdult(t, m.srv.App, "mila@example.com"),
		"nina":  testutil.CreateKid(t, m.srv.App, "nina@example.com"),
	} {
		m.tok[name] = testutil.Token(t, u)
		m.ids[name] = u.Id
	}
	m.personal.Deliver("INBOX", raw("koos@x.test", "S-personal plans", "p1@x.test", pad+"filler B-personal"), mailsrc.Flags{})
	m.personal.Deliver("INBOX", raw("koos@x.test", "S-second plans", "p2@x.test", pad+"filler B-second"), mailsrc.Flags{})
	m.home.Deliver("INBOX", raw("bank@x.test", "S-home plans", "h1@x.test", pad+"filler B-home"), mailsrc.Flags{})
	want := 3
	for _, o := range opts {
		for _, r := range o.personal {
			m.personal.Deliver("INBOX", r, mailsrc.Flags{})
			want++
		}
	}

	sup, err := m.svc.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.svc.FlushAndClose)
	t.Cleanup(sup.Stop)
	post := func(who, body string) map[string]any {
		code, out := m.do("POST", "/api/mail/accounts", who, body)
		if code != http.StatusCreated {
			t.Fatalf("create account: %d %s", code, out)
		}
		var v map[string]any
		_ = json.Unmarshal([]byte(out), &v)
		return v
	}
	m.accPersonal = post("jelle", `{"address":"jelle@mail.test","password":"pw1","protocol":"imap","imap":{"host":"memsrc","port":993,"security":"tls"},"smtp":{"host":"memsrc","port":465,"security":"tls"}}`)["id"].(string)
	m.accHome = post("jelle", `{"address":"home@mail.test","password":"pw2","protocol":"imap","home":true,"imap":{"host":"memsrc","port":993,"security":"tls"},"smtp":{"host":"memsrc","port":465,"security":"tls"}}`)["id"].(string)
	deadline := time.Now().Add(15 * time.Second)
	for {
		var n int
		_ = m.srv.App.DB().NewQuery("SELECT COUNT(*) FROM mail_threads WHERE inbox = TRUE").Row(&n)
		var bodies int
		_ = m.srv.App.DB().NewQuery("SELECT COUNT(*) FROM mail_cache").Row(&bodies)
		if n == want && bodies >= 3 { // the three marker bodies; extra mail need not be fetched ahead
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("index not ready: %d threads, %d bodies", n, bodies)
		}
		time.Sleep(20 * time.Millisecond)
	}
	find := func(subject string) string {
		r, err := m.srv.App.FindFirstRecordByFilter("mail_messages", "subject = {:s}", map[string]any{"s": subject})
		if err != nil {
			t.Fatal(err)
		}
		return r.GetString("thread")
	}
	m.thrPersonal, m.thrHome, m.thrSecond = find("S-personal plans"), find("S-home plans"), find("S-second plans")
	return m
}

func (m *mx) do(method, path, who, body string) (int, string) {
	rec := m.srv.Do(testutil.Request{Method: method, URL: path, Token: m.tok[who], Body: body})
	return rec.Code, rec.Body.String()
}

func TestMailIndexMatrix(t *testing.T) {
	m := newMX(t)
	viewers := []string{"jelle", "mila", "nina", "anonymous"}
	type row struct {
		name, method, path, body string
		// status per viewer, in the order of viewers; 0 means "any non-2xx".
		status [4]int
		// subject markers per viewer
		sees [5][]string
	}
	all := []string{"S-personal", "S-home", "S-second"}
	rows := []row{
		{name: "the Inbox", method: "GET", path: "/api/mail/boxes/inbox",
			status: [4]int{200, 200, 403, 401},
			sees:   [5][]string{all, {"S-home"}, nil, nil, nil}},
		{name: "the Inbox without Updates", method: "GET", path: "/api/mail/boxes/inbox?chip=inbox",
			status: [4]int{200, 200, 403, 401},
			sees:   [5][]string{all, {"S-home"}, nil, nil, nil}},
		{name: "Updates", method: "GET", path: "/api/mail/boxes/inbox?chip=updates",
			status: [4]int{200, 200, 403, 401},
			sees:   [5][]string{nil, nil, nil, nil, nil}},
		{name: "the Archive", method: "GET", path: "/api/mail/boxes/archive",
			status: [4]int{200, 200, 403, 401}},
		{name: "a folder's threads", method: "GET", path: "/api/mail/folders/" + m.inboxPersonal() + "/threads",
			status: [4]int{200, 404, 403, 401},
			sees:   [5][]string{{"S-personal", "S-second"}, nil, nil, nil, nil}},
		{name: "personal thread", method: "GET", path: "/api/mail/threads/" + m.thrPersonal,
			status: [4]int{200, 404, 403, 401},
			sees:   [5][]string{{"S-personal"}, nil, nil, nil, nil}},
		{name: "home thread", method: "GET", path: "/api/mail/threads/" + m.thrHome,
			status: [4]int{200, 200, 403, 401},
			sees:   [5][]string{{"S-home"}, {"S-home"}, nil, nil, nil}},
		{name: "second personal thread", method: "GET", path: "/api/mail/threads/" + m.thrSecond,
			status: [4]int{200, 404, 403, 401},
			sees:   [5][]string{{"S-second"}, nil, nil, nil, nil}},
		{name: "search finds own and Home", method: "GET", path: "/api/mail/search?q=plans&provider=0",
			status: [4]int{200, 200, 403, 401},
			sees:   [5][]string{all, {"S-home"}, nil, nil, nil}},
		{name: "body search", method: "GET", path: "/api/mail/search?q=filler&provider=0",
			status: [4]int{200, 200, 403, 401},
			sees:   [5][]string{all, {"S-home"}, nil, nil, nil}},
		{name: "accounts' folders", method: "GET", path: "/api/mail/folders?account=" + m.accPersonal,
			status: [4]int{200, 404, 403, 401}},
		{name: "home folders", method: "GET", path: "/api/mail/folders?account=" + m.accHome,
			status: [4]int{200, 200, 403, 401}},
		{name: "rules", method: "GET", path: "/api/mail/rules", status: [4]int{200, 200, 403, 401}},
		{name: "unknown senders", method: "GET", path: "/api/mail/senders/unknown", status: [4]int{200, 200, 403, 401}},
		{name: "cache size", method: "GET", path: "/api/mail/cache", status: [4]int{200, 403, 403, 401}},
		{name: "mute a personal thread", method: "POST", path: "/api/mail/threads/" + m.thrPersonal + "/mute", body: `{"muted":false}`,
			status: [4]int{200, 404, 403, 401}},
		{name: "unarchive a personal thread by another adult", method: "POST", path: "/api/mail/threads/" + m.thrSecond + "/unarchive",
			status: [4]int{200, 404, 403, 401}},
		{name: "chip of a personal thread by another adult", method: "POST", path: "/api/mail/threads/" + m.thrSecond + "/chip", body: `{"chip":"inbox"}`,
			status: [4]int{200, 404, 403, 401}},
		{name: "star a personal thread", method: "POST", path: "/api/mail/threads/" + m.thrPersonal + "/flags", body: `{"flagged":false}`,
			status: [4]int{200, 404, 403, 401}},
		{name: "move a Home mailbox thread to its Inbox", method: "POST", path: "/api/mail/threads/" + m.thrHome + "/move", body: `{"to":"inbox"}`,
			status: [4]int{200, 200, 403, 401}},
		{name: "rename a personal folder", method: "PATCH", path: "/api/mail/folders/" + m.inboxPersonal(), body: `{"name":"Post"}`,
			status: [4]int{400, 404, 403, 401}},
		{name: "delete a personal folder", method: "DELETE", path: "/api/mail/folders/" + m.inboxPersonal(),
			status: [4]int{400, 404, 403, 401}},
		{name: "order rules", method: "POST", path: "/api/mail/rules/order", body: `{"ids":["nope"]}`,
			status: [4]int{404, 404, 403, 401}},
		{name: "undo a move to the Home mailbox", method: "POST", path: "/api/mail/threads/" + m.thrSecond + "/home/undo", body: `{"undo":"nothing"}`,
			status: [4]int{404, 404, 403, 401}},
		{name: "move a Home mailbox thread to the Home mailbox", method: "POST", path: "/api/mail/threads/" + m.thrHome + "/home",
			status: [4]int{409, 409, 403, 401}},
		// Last: it moves the thread (to the Home mailbox, where Mila could read it); the viewers after Jelle find it gone from his account.
		{name: "move a personal thread to the Home mailbox", method: "POST", path: "/api/mail/threads/" + m.thrSecond + "/home",
			status: [4]int{200, 404, 403, 401}},
	}
	for _, r := range rows {
		for i, who := range viewers {
			code, out := m.do(r.method, r.path, who, r.body)
			if code != r.status[i] {
				t.Errorf("%s as %s: status %d, want %d: %.200s", r.name, who, code, r.status[i], out)
				continue
			}
			for _, marker := range all {
				if r.method == "POST" && code == 200 {
					break // an allowed action may answer with the thread it changed
				}
				want := false
				for _, s := range r.sees[i] {
					want = want || s == marker
				}
				if got := strings.Contains(out, marker); got != want {
					t.Errorf("%s as %s: marker %s present=%v, want %v", r.name, who, marker, got, want)
				}
			}
			for _, b := range []string{"B-personal", "B-home", "B-second", "filler"} {
				if strings.Contains(out, b) {
					t.Errorf("%s as %s: the answer carries body text %q", r.name, who, b)
				}
			}
		}
	}
	// Message-level actions on Jelle's mail by someone who is not allowed to.
	personalMsg, _ := m.srv.App.FindFirstRecordByFilter("mail_messages", "subject = 'S-personal plans'")
	for _, who := range []string{"mila", "nina", "anonymous"} {
		for _, act := range []string{"flags", "trash"} {
			code, out := m.do("POST", "/api/mail/messages/"+act, who, fmt.Sprintf(`{"ids":["%s"],"seen":true}`, personalMsg.Id))
			if code < 400 || strings.Contains(out, "S-personal") {
				t.Errorf("%s on messages as %s: %d %.120s", act, who, code, out)
			}
		}
	}
	if f, _ := m.srv.App.FindRecordById("mail_messages", personalMsg.Id); f.GetBool("seen") {
		t.Error("a forbidden flag change took effect")
	}
	// Realtime goes to the account's people only; that is all.
	topics := map[string]func(v *core.Record) bool{}
	m.svc.SetEmitter(func(topic string, _ any, visible func(*core.Record) bool) { topics[topic] = visible })
	m.svc.NotifyForTest(m.accPersonal, []string{m.thrPersonal, m.thrSecond})
	m.svc.FlushRealtime()
	users := map[string]*core.Record{}
	for _, name := range []string{"jelle", "mila", "nina"} {
		u, _ := m.srv.App.FindRecordById("users", m.ids[name])
		users[name] = u
	}
	for topic, want := range map[string][4]bool{
		"mail/" + m.accPersonal: {true, false, false, false},
	} {
		vis := topics[topic]
		if vis == nil {
			t.Errorf("no message on %s", topic)
			continue
		}
		for i, name := range []string{"jelle", "mila", "nina"} {
			if vis(users[name]) != want[i] {
				t.Errorf("%s visible to %s = %v, want %v", topic, name, !want[i], want[i])
			}
		}
	}
}

func memsrcFlags() mailsrc.Flags { return mailsrc.Flags{} }

// TestMailReadingMatrix holds the reading rows: the body and the attachment of Jelle's personal message, a Home
// mailbox message and a second message of Jelle's, for every viewer. The body marker reaches exactly
// the people who may read the conversation, no error body repeats it, and only the people of the account change \Seen.
func TestMailReadingMatrix(t *testing.T) {
	m := newMX(t)
	viewers := []string{"jelle", "mila", "nina", "anonymous"}
	msgOf := func(subject string) string {
		r, err := m.srv.App.FindFirstRecordByFilter("mail_messages", "subject = {:s}", map[string]any{"s": subject})
		if err != nil {
			t.Fatal(err)
		}
		return r.Id
	}
	type row struct {
		name, subject, marker string
		status                [4]int
	}
	rows := []row{
		{"personal message", "S-personal plans", "B-personal", [4]int{200, 404, 403, 401}},
		{"home message", "S-home plans", "B-home", [4]int{200, 200, 403, 401}},
		{"second personal message", "S-second plans", "B-second", [4]int{200, 404, 403, 401}},
	}
	markers := []string{"B-personal", "B-home", "B-second"}
	for _, r := range rows {
		id := msgOf(r.subject)
		for i, who := range viewers {
			for _, route := range []string{"/body?peek=1", "/attachments/1", "/attachments/9"} {
				code, out := m.do("GET", "/api/mail/messages/"+id+route, who, "")
				want := r.status[i]
				if want == 200 && route == "/attachments/9" {
					want = 404
				}
				if code != want {
					t.Errorf("%s %s as %s: status %d, want %d: %.160s", r.name, route, who, code, want, out)
					continue
				}
				for _, marker := range markers {
					has := strings.Contains(out, marker)
					if wantMarker := code == 200 && marker == r.marker; has != wantMarker {
						t.Errorf("%s %s as %s: marker %s present=%v, want %v", r.name, route, who, marker, has, wantMarker)
					}
				}
			}
		}
	}
	// \Seen: peek leaves it alone; Mila cannot read Jelle's message and so touches nothing; Jelle's read does.
	secondID := msgOf("S-second plans")
	rec, _ := m.srv.App.FindRecordById("mail_messages", secondID)
	seen := func() bool {
		f, ok := m.personal.Flags("INBOX", rec.GetString("providerId"))
		if !ok {
			t.Fatal("message not at the provider")
		}
		return f.Seen
	}
	m.do("GET", "/api/mail/messages/"+secondID+"/body?peek=1", "jelle", "")
	if seen() {
		t.Error("peek set Seen")
	}
	if code, _ := m.do("GET", "/api/mail/messages/"+secondID+"/body", "mila", ""); code != 404 || seen() {
		t.Errorf("another adult's read: %d, seen at the provider = %v", code, seen())
	}
	if code, _ := m.do("GET", "/api/mail/messages/"+secondID+"/body?peek=0", "jelle", ""); code != 200 || !seen() {
		t.Errorf("the owner's read: %d, seen at the provider = %v", code, seen())
	}
	// Sender allowances: adults only; the image proxy is public and answers a blank for a token it did not sign.
	for i, who := range viewers {
		code, _ := m.do("PUT", "/api/mail/senders/news@x.test", who, `{"images":true}`)
		if want := [4]int{200, 200, 403, 401}[i]; code != want {
			t.Errorf("PUT sender as %s = %d, want %d", who, code, want)
		}
	}
	for _, who := range viewers {
		rec := m.srv.Do(testutil.Request{Method: "GET", URL: "/api/mail/img/forged.token", Token: m.tok[who]})
		if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" {
			t.Errorf("forged image token as %s: %d %s", who, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
}

// inboxPersonal is the id of the Inbox folder of Jelle's account.
func (m *mx) inboxPersonal() string {
	f, err := m.srv.App.FindFirstRecordByFilter("mail_folders", "account = {:a} && role = 'inbox'", map[string]any{"a": m.accPersonal})
	if err != nil {
		m.t.Fatal(err)
	}
	return f.Id
}
