// @file fakedeliver.go
// @description POST /api/fake/mail/deliver and GET /api/fake/mail/outbox (HARBOUR_FAKE=1 only, never mounted otherwise): the first puts a new message (plain text, with an optional HTML part and an optional iMIP calendar part) in the Inbox of one of the fake household's in-memory mailboxes (or, with folder "Sent", in the Sent folder of the mailbox that is `from`), so an e2e spec can make "new mail arrive" and see the realtime update or the notice it causes; the second lists what the fake mailboxes have sent, so a spec can read an e-mailed link or an iMIP reply.
// Used by: carewire.go (registered with the fake push routes), mailwire.go (keeps the boxes).
package server

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/memsrc"
)

var (
	fakeBoxesMu sync.Mutex
	fakeBoxes   = map[core.App][]*memsrc.Box{}
)

// keepFakeBoxes remembers the in-memory mailboxes of an app for the delivery route.
func keepFakeBoxes(app core.App, boxes []*memsrc.Box) {
	fakeBoxesMu.Lock()
	fakeBoxes[app] = boxes
	fakeBoxesMu.Unlock()
}

type fakeDelivery struct {
	To       string `json:"to"`
	From     string `json:"from"`
	FromName string `json:"fromName"`
	Subject  string `json:"subject"`
	Body     string `json:"body"`
	HTML     string `json:"html"`   // optional: the message becomes multipart/alternative
	ICS      string `json:"ics"`    // optional: an iMIP calendar part
	Method   string `json:"method"` // the calendar part's method, REQUEST when ics is set
	// InReplyTo is the Message-ID (without brackets) this message answers, so it joins that thread.
	InReplyTo string `json:"inReplyTo"`
	// Folder is "Sent" to file the message as one the mailbox's owner sent (from is the mailbox, to the recipient); empty is the Inbox of `to`.
	Folder string `json:"folder"`
}

// threadHeaders makes the headers that put a delivery into the thread of the message it answers.
func threadHeaders(inReplyTo string) string {
	id := strings.Trim(headerSafe(strings.TrimSpace(inReplyTo)), "<>")
	if id == "" {
		return ""
	}
	return "In-Reply-To: <" + id + ">\r\nReferences: <" + id + ">\r\n"
}

// headerSafe keeps a value to one line of a header.
func headerSafe(s string) string { return strings.NewReplacer("\r", " ", "\n", " ").Replace(s) }

// crlf gives a text CRLF line ends.
func crlf(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

// buildFakeMessage writes the RFC 822 message of a delivery.
func buildFakeMessage(d fakeDelivery, id string) string {
	head := fmt.Sprintf("From: %q <%s>\r\nTo: <%s>\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s>\r\nMIME-Version: 1.0\r\n%s",
		headerSafe(d.FromName), headerSafe(d.From), headerSafe(d.To), headerSafe(d.Subject), time.Now().Format(time.RFC1123Z), id, threadHeaders(d.InReplyTo))
	if d.HTML == "" && d.ICS == "" {
		return head + "Content-Type: text/plain; charset=utf-8\r\n\r\n" + d.Body + "\r\n"
	}
	const b = "fake-delivery-boundary"
	out := head + "Content-Type: multipart/alternative; boundary=" + b + "\r\n\r\n"
	out += "--" + b + "\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + crlf(d.Body) + "\r\n"
	if d.HTML != "" {
		out += "--" + b + "\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" + crlf(d.HTML) + "\r\n"
	}
	if d.ICS != "" {
		method := strings.ToUpper(strings.TrimSpace(headerSafe(d.Method)))
		if method == "" {
			method = "REQUEST"
		}
		out += "--" + b + "\r\nContent-Type: text/calendar; charset=utf-8; method=" + method + "\r\n\r\n" + crlf(d.ICS) + "\r\n"
	}
	return out + "--" + b + "--\r\n"
}

func registerFakeMailDelivery(r *router.Router[*core.RequestEvent], app core.App) {
	boxesOf := func() []*memsrc.Box {
		fakeBoxesMu.Lock()
		defer fakeBoxesMu.Unlock()
		return fakeBoxes[app]
	}
	r.POST("/api/fake/mail/deliver", func(e *core.RequestEvent) error {
		if _, err := household.Require(e, household.RoleAdult); err != nil {
			return err
		}
		var d fakeDelivery
		if err := e.BindBody(&d); err != nil || d.To == "" || d.From == "" {
			return router.NewBadRequestError("to and from are required.", nil)
		}
		folder, owner, flags := "INBOX", d.To, mailsrc.Flags{}
		if strings.EqualFold(d.Folder, "Sent") {
			folder, owner, flags = "Sent", d.From, mailsrc.Flags{Seen: true}
		}
		for _, b := range boxesOf() {
			if strings.EqualFold(b.Address, owner) {
				id := fmt.Sprintf("fake-%d@harbour.test", time.Now().UnixNano())
				b.Deliver(folder, []byte(buildFakeMessage(d, id)), flags)
				return e.NoContent(http.StatusNoContent)
			}
		}
		return router.NewNotFoundError("That mailbox does not exist.", nil)
	})
	r.GET("/api/fake/mail/outbox", func(e *core.RequestEvent) error {
		if _, err := household.Require(e, household.RoleAdult); err != nil {
			return err
		}
		type sent struct {
			Box  string   `json:"box"`
			From string   `json:"from"`
			Rcpt []string `json:"rcpt"`
			Raw  string   `json:"raw"`
		}
		out := []sent{}
		for _, b := range boxesOf() {
			for _, m := range b.Outgoing() {
				out = append(out, sent{Box: b.Address, From: m.From, Rcpt: m.Rcpt, Raw: string(m.Raw)})
			}
		}
		return e.JSON(http.StatusOK, out)
	})
}
