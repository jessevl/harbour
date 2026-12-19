// @file compose_rich_e2e_test.go
// @description Compose end to end against the seed through the API: a mail written with a bold word, a link, lists
// and a quote is saved and restored with its formatting, survives Undo, and arrives at the provider as
// multipart/alternative whose HTML part keeps the formatting (nothing else) and whose plain-text part reads cleanly;
// a reply and a forward of an HTML mail quote the original with its formatting; recipient suggestions come from the
// Family book and from correspondents in no book, never from another person's Only mine, and not at all for a kid;
// a draft in the Home mailbox is shared by the adults (Mila opens, saves and sends Jelle's) while one in Jelle's own
// account is 404 to her.
// Used by: go test.
package mail_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	gomail "github.com/emersion/go-message/mail"

	"harbour/internal/mailsrc"
	"harbour/internal/seed"
	"harbour/internal/testutil"
)

// callAs calls the API with another person's token.
func (c *composeE2E) callAs(token, method, path, body string) (int, string) {
	rec := c.srv.Do(testutil.Request{Method: method, URL: path, Token: token, Body: body})
	return rec.Code, rec.Body.String()
}

func (c *composeE2E) tokenOf(email string) string {
	c.t.Helper()
	u, err := c.srv.App.FindAuthRecordByEmail("users", email)
	if err != nil {
		c.t.Fatal(err)
	}
	return testutil.Token(c.t, u)
}

func (c *composeE2E) kidToken() string {
	c.t.Helper()
	u, err := c.srv.App.FindFirstRecordByFilter("users", "role = 'kid'")
	if err != nil {
		c.t.Fatal(err)
	}
	return testutil.Token(c.t, u)
}

// parts reads the text/plain and text/html parts of a delivered message and its top content type.
func parts(t *testing.T, raw []byte) (ctype, text, html string) {
	t.Helper()
	r, err := gomail.CreateReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	ctype, _, _ = r.Header.ContentType()
	for {
		p, err := r.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		h, ok := p.Header.(*gomail.InlineHeader)
		if !ok {
			continue
		}
		mt, _, _ := h.ContentType()
		b, _ := io.ReadAll(p.Body)
		switch mt {
		case "text/plain":
			text = string(b)
		case "text/html":
			html = string(b)
		}
	}
	return ctype, text, html
}

const richIn = `<p>Hi <b>Wil</b>,</p><p>Here is <a href="https://example.org/plan" onclick="steal()">the plan</a> <span style="color:red">for</span> Saturday:</p>` +
	`<ul><li>Bread</li><li><em>Milk</em></li></ul><ol><li>Pick up Nina</li><li>Drive home</li></ol>` +
	`<blockquote><p>Can Nina come?</p></blockquote><p><br></p><p>Jelle</p><script>alert(1)</script><img src="https://t.example/p.gif">`

const richHTML = `<p>Hi <strong>Wil</strong>,</p><p>Here is <a href="https://example.org/plan">the plan</a> <span style="color:#ff0000">for</span> Saturday:</p>` +
	`<ul><li>Bread</li><li><em>Milk</em></li></ul><ol><li>Pick up Nina</li><li>Drive home</li></ol>` +
	`<blockquote><p>Can Nina come?</p></blockquote><p><br></p><p>Jelle</p>`

const richText = "Hi Wil,\nHere is the plan <https://example.org/plan> for Saturday:\n- Bread\n- Milk\n1. Pick up Nina\n2. Drive home\n> Can Nina come?\n\nJelle"

func TestFormattedMailArrivesWithItsFormattingAndReadablePlainText(t *testing.T) {
	c := newComposeE2E(t)
	d := c.must("POST", "/api/mail/drafts", `{"kind":"new"}`)
	id := d["id"].(string)
	body := fmt.Sprintf(`{"to":[{"name":"Wil de Vries","address":"wil@example.org"}],"subject":"Saturday","body":{"text":"whatever the client thought","html":%q},"version":%v}`, richIn, d["version"])
	d = c.must("PUT", "/api/mail/drafts/"+id, body)
	if b := d["body"].(jm); b["html"] != richHTML || b["text"] != richText {
		t.Fatalf("saved body:\nhtml %q\ntext %q", b["html"], b["text"])
	}
	// The draft keeps the formatting when it is opened again.
	if b := c.must("GET", "/api/mail/drafts/"+id, "")["body"].(jm); b["html"] != richHTML {
		t.Errorf("reopened html = %q", b["html"])
	}

	// Undo brings the draft back with its formatting.
	sent := c.mustStatus(http.StatusAccepted, "POST", "/api/mail/drafts/"+id+"/send", fmt.Sprintf(`{"version":%v}`, d["version"]))
	c.pass(3 * time.Second)
	if out := c.must("DELETE", "/api/mail/outbox/"+sent["outbox"].(string), ""); out["draft"] != id {
		t.Fatalf("undo = %v", out)
	}
	d = c.must("GET", "/api/mail/drafts/"+id, "")
	if b := d["body"].(jm); b["html"] != richHTML || b["text"] != richText {
		t.Fatalf("after Undo: %v", b)
	}

	// Sent: one multipart/alternative with both parts.
	c.mustStatus(http.StatusAccepted, "POST", "/api/mail/drafts/"+id+"/send", fmt.Sprintf(`{"version":%v}`, d["version"]))
	c.pass(11 * time.Second)
	c.waitOutgoing(1)
	ctype, text, html := parts(t, c.outgoing()[0].Raw)
	if ctype != "multipart/alternative" {
		t.Errorf("content type = %s", ctype)
	}
	if strings.TrimRight(html, "\r\n") != richHTML {
		t.Errorf("html part:\n got %q\nwant %q", html, richHTML)
	}
	if got := strings.ReplaceAll(strings.TrimRight(text, "\r\n"), "\r\n", "\n"); got != richText {
		t.Errorf("text part:\n got %q\nwant %q", got, richText)
	}
	for _, bad := range []string{"<script", "onclick", "<img", "steal()", "font-family", "position"} {
		if strings.Contains(html, bad) {
			t.Errorf("the html part carries %q", bad)
		}
	}
}

func htmlMail(from, subject, id, text, html string) []byte {
	return []byte("From: Wil de Vries <" + from + ">\r\nTo: jelle@harbour.test\r\nSubject: " + subject + "\r\nDate: Tue, 03 Nov 2026 09:00:00 +0100\r\nMessage-ID: <" + id + ">\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/alternative; boundary=b1\r\n\r\n--b1\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + text +
		"\r\n--b1\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" + html + "\r\n--b1--\r\n")
}

func TestFormattedReplyAndForwardQuoteTheOriginalWithItsFormatting(t *testing.T) {
	c := newComposeE2E(t)
	c.boxes[0].Deliver("INBOX", htmlMail("wil@example.org", "Weekend plans", "rich-1@example.org",
		"Can Nina come?\n- Saturday\n- Sunday\nSee the map",
		`<html><head><style>p{color:red}</style></head><body><div>Can <b>Nina</b> come?</div><ul><li>Saturday</li><li>Sunday</li></ul><p>See <a href="https://example.org/map">the map</a></p></body></html>`), mailsrc.Flags{})
	orig := c.messageIDOf("Weekend plans")
	quoted := `<p>Can <strong>Nina</strong> come?</p><ul><li>Saturday</li><li>Sunday</li></ul><p>See <a href="https://example.org/map">the map</a></p>`

	reply := c.must("POST", "/api/mail/drafts", `{"kind":"reply","replyTo":"`+orig+`"}`)
	rb := reply["body"].(jm)
	if h := rb["html"].(string); !strings.HasPrefix(h, "<p><br></p>") || !strings.Contains(h, "wrote:</p><blockquote>"+quoted+"</blockquote>") {
		t.Errorf("reply html = %q", h)
	}
	if txt := rb["text"].(string); !strings.Contains(txt, "> Can Nina come?\n> - Saturday\n> - Sunday\n> See the map <https://example.org/map>") {
		t.Errorf("reply text = %q", txt)
	}

	fwd := c.must("POST", "/api/mail/drafts", `{"kind":"forward","forward":"`+orig+`"}`)
	fb := fwd["body"].(jm)
	if h := fb["html"].(string); !strings.Contains(h, "Forwarded message") || !strings.Contains(h, quoted) || strings.Contains(h, "<blockquote>") {
		t.Errorf("forward html = %q", h)
	}
	if txt := fb["text"].(string); !strings.Contains(txt, "Subject: Weekend plans\nTo: jelle@harbour.test\n\nCan Nina come?\n- Saturday") {
		t.Errorf("forward text = %q", txt)
	}

	// The reply is written above the quote and sent: the quote arrives with its formatting.
	html := "<p>Yes, <strong>Saturday</strong>!</p>" + rb["html"].(string)
	c.must("PUT", "/api/mail/drafts/"+reply["id"].(string), fmt.Sprintf(`{"to":[{"address":"wil@example.org"}],"subject":"Re: Weekend plans","body":{"html":%q},"version":%v}`, html, reply["version"]))
	d := c.must("GET", "/api/mail/drafts/"+reply["id"].(string), "")
	c.mustStatus(http.StatusAccepted, "POST", "/api/mail/drafts/"+reply["id"].(string)+"/send", fmt.Sprintf(`{"version":%v}`, d["version"]))
	c.pass(11 * time.Second)
	c.waitOutgoing(1)
	_, text, got := parts(t, c.outgoing()[0].Raw)
	if !strings.HasPrefix(got, "<p>Yes, <strong>Saturday</strong>!</p>") || !strings.Contains(got, "<blockquote>"+quoted+"</blockquote>") {
		t.Errorf("sent html = %q", got)
	}
	if !strings.HasPrefix(text, "Yes, Saturday!") || !strings.Contains(strings.ReplaceAll(text, "\r\n", "\n"), "> - Sunday") {
		t.Errorf("sent text = %q", text)
	}
}

func hitsOf(t *testing.T, code int, out string) []map[string]any {
	t.Helper()
	if code != http.StatusOK {
		t.Fatalf("recipients = %d %s", code, out)
	}
	var hits []map[string]any
	if err := json.Unmarshal([]byte(out), &hits); err != nil {
		t.Fatal(err)
	}
	return hits
}

func hasAddress(hits []map[string]any, address string) bool {
	for _, h := range hits {
		if h["address"] == address {
			return true
		}
		members, _ := h["members"].([]any)
		for _, m := range members {
			if m.(map[string]any)["address"] == address {
				return true
			}
		}
	}
	return false
}

func TestRecipientSuggestionsFromTheBooksAndCorrespondents(t *testing.T) {
	c := newComposeE2E(t)
	// Ben writes to Jelle; he is in no address book.
	c.boxes[0].Deliver("INBOX", []byte("From: Ben Coach <ben.coach@club.example>\r\nTo: jelle@harbour.test\r\nSubject: Training moved\r\nDate: Tue, 03 Nov 2026 09:00:00 +0100\r\nMessage-ID: <ben-1@club.example>\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nTraining is at 17:00 this week.\r\n"), mailsrc.Flags{})
	c.threadOf("Training moved")
	jelle, mila := c.jelle, c.tokenOf(seed.MilaMail)
	get := func(token, q string) (int, string) {
		return c.callAs(token, "GET", "/api/mail/recipients?limit=50&q="+url.QueryEscape(q), "")
	}
	search := func(token, q string) []map[string]any {
		code, out := get(token, q)
		return hitsOf(t, code, out)
	}

	// A card of the Family book, as a person and inside its home.
	hits := search(jelle, "wil")
	if len(hits) == 0 || !hasAddress(hits, "wil@example.org") {
		t.Fatalf("wil = %v", hits)
	}
	var card bool
	for _, h := range hits {
		card = card || (h["kind"] == "person" && h["address"] == "wil@example.org" && h["card"] != nil && h["card"] != "")
	}
	if !card {
		t.Errorf("Wil's card is not suggested: %v", hits)
	}
	// A correspondent in no book, by name and by address.
	for _, q := range []string{"ben", "club.example"} {
		hits = search(jelle, q)
		if len(hits) == 0 || hits[0]["address"] != "ben.coach@club.example" || hits[0]["name"] != "Ben Coach" || hits[0]["card"] != nil {
			t.Errorf("%q = %v", q, hits)
		}
	}
	// Jelle's Only mine is his: Mila never gets a card from it, nor his personal correspondents.
	var mine struct {
		Data string `db:"data"`
	}
	err := c.srv.App.DB().NewQuery(`SELECT o.data FROM dav_objects o JOIN dav_collections col ON col.id = o.collection
		WHERE col.kind = 'addressbook' AND col.owner != '' AND o.data LIKE '%EMAIL%' LIMIT 1`).One(&mine)
	if err != nil {
		t.Fatal(err)
	}
	email := ""
	for _, l := range strings.Split(mine.Data, "\n") {
		if strings.HasPrefix(l, "EMAIL") {
			email = strings.TrimSpace(l[strings.Index(l, ":")+1:])
		}
	}
	if !hasAddress(search(jelle, email), email) {
		t.Errorf("Jelle's own card %s is not suggested to him", email)
	}
	if hasAddress(search(mila, email), email) {
		t.Errorf("Mila is offered %s from Jelle's Only mine", email)
	}
	if hasAddress(search(mila, "ben"), "ben.coach@club.example") {
		t.Error("Mila is offered a correspondent of Jelle's own account")
	}
	if !hasAddress(search(mila, "wil"), "wil@example.org") {
		t.Error("Mila does not get the Family book")
	}
	// A kid gets nothing: not the books, not anyone's correspondents.
	code, out := get(c.kidToken(), "wil")
	if code != http.StatusForbidden || strings.Contains(out, "@") {
		t.Errorf("a kid's suggestions = %d %s", code, out)
	}
}

func TestHomeMailboxDraftsAreSharedByTheAdultsPersonalOnesStayPrivate(t *testing.T) {
	c := newComposeE2E(t)
	mila := c.tokenOf(seed.MilaMail)
	var home, personal string
	for _, f := range c.listOf("/api/mail/from") {
		if f["home"] == true {
			home = f["account"].(string)
		} else {
			personal = f["account"].(string)
		}
	}
	shared := c.must("POST", "/api/mail/drafts", `{"kind":"new","account":"`+home+`"}`)
	private := c.must("POST", "/api/mail/drafts", `{"kind":"new","account":"`+personal+`"}`)
	c.must("PUT", "/api/mail/drafts/"+shared["id"].(string), fmt.Sprintf(`{"to":[{"address":"wil@example.org"}],"subject":"S-home-draft","body":{"html":"<p>Dear <strong>Wil</strong></p>"},"version":%v}`, shared["version"]))
	c.must("PUT", "/api/mail/drafts/"+private["id"].(string), fmt.Sprintf(`{"to":[{"address":"wil@example.org"}],"subject":"S-own-draft","body":{"text":"B-own words"},"version":%v}`, private["version"]))

	// Mila lists and opens the Home draft, not Jelle's own.
	code, out := c.callAs(mila, "GET", "/api/mail/drafts", "")
	if code != http.StatusOK || !strings.Contains(out, "S-home-draft") || strings.Contains(out, "S-own-draft") || strings.Contains(out, "B-own") {
		t.Fatalf("Mila's drafts = %d %s", code, out)
	}
	for _, m := range []string{"GET", "DELETE"} {
		if code, out := c.callAs(mila, m, "/api/mail/drafts/"+private["id"].(string), ""); code != http.StatusNotFound || strings.Contains(out, "S-own") || strings.Contains(out, "B-own") {
			t.Errorf("Mila %s Jelle's own draft = %d %s", m, code, out)
		}
	}
	if code, _ := c.callAs(mila, "PUT", "/api/mail/drafts/"+private["id"].(string), `{"subject":"x","version":2}`); code != http.StatusNotFound {
		t.Errorf("Mila saved Jelle's own draft: %d", code)
	}
	if code, _ := c.callAs(mila, "POST", "/api/mail/drafts/"+private["id"].(string)+"/send", `{"version":2}`); code != http.StatusNotFound {
		t.Errorf("Mila sent Jelle's own draft: %d", code)
	}
	code, out = c.callAs(mila, "GET", "/api/mail/drafts/"+shared["id"].(string), "")
	var d map[string]any
	_ = json.Unmarshal([]byte(out), &d)
	if code != http.StatusOK || d["writer"] == "" || !strings.Contains(out, "<strong>Wil</strong>") {
		t.Fatalf("Mila opens the Home draft = %d %s", code, out)
	}
	// She finishes it and sends it from the Home mailbox.
	code, out = c.callAs(mila, "PUT", "/api/mail/drafts/"+shared["id"].(string), fmt.Sprintf(`{"to":[{"address":"wil@example.org"}],"subject":"S-home-draft","body":{"html":"<p>Dear <strong>Wil</strong>, see you Saturday. Mila</p>"},"version":%v}`, d["version"]))
	_ = json.Unmarshal([]byte(out), &d)
	if code != http.StatusOK {
		t.Fatalf("Mila saves = %d %s", code, out)
	}
	if code, out := c.callAs(mila, "POST", "/api/mail/drafts/"+shared["id"].(string)+"/send", fmt.Sprintf(`{"version":%v}`, d["version"])); code != http.StatusAccepted {
		t.Fatalf("Mila sends = %d %s", code, out)
	}
	c.pass(11 * time.Second)
	c.until("the Home mailbox to send", func() bool { return len(c.boxes[2].Outgoing()) == 1 })
	if _, _, html := parts(t, c.boxes[2].Outgoing()[0].Raw); !strings.Contains(html, "see you Saturday. Mila") {
		t.Errorf("sent = %q", html)
	}
	// A kid never sees either.
	kid := c.kidToken()
	for _, path := range []string{"/api/mail/drafts", "/api/mail/drafts/" + shared["id"].(string), "/api/mail/drafts/" + private["id"].(string)} {
		if code, out := c.callAs(kid, "GET", path, ""); code != http.StatusForbidden || strings.Contains(out, "S-") {
			t.Errorf("a kid GET %s = %d %s", path, code, out)
		}
	}
	// Jelle moving a Home draft to his own account makes it his alone.
	again := c.must("POST", "/api/mail/drafts", `{"kind":"new","account":"`+home+`"}`)
	c.must("PUT", "/api/mail/drafts/"+again["id"].(string), fmt.Sprintf(`{"account":%q,"subject":"S-moved","version":%v}`, personal, again["version"]))
	if code, _ := c.callAs(mila, "GET", "/api/mail/drafts/"+again["id"].(string), ""); code != http.StatusNotFound {
		t.Errorf("a draft moved to Jelle's own account is still Mila's to open: %d", code)
	}
	var n int
	_ = c.srv.App.DB().NewQuery("SELECT COUNT(*) FROM mail_drafts WHERE id = {:id}").Bind(dbx.Params{"id": again["id"]}).Row(&n)
	if n != 1 {
		t.Errorf("the moved draft is gone")
	}
}
