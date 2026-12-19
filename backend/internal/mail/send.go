// @file send.go
// @description Building the message of compose.md, "Sending": MIME with go-message (multipart/alternative of the plain text and the HTML of the compose set, a text/calendar alternative for an invitation, attachments as multipart/mixed), a new Message-ID on the account's domain, In-Reply-To and References for replies, the Date of the moment, homes expanded to their adult members, and never a Disposition-Notification-To (no read receipts, ever).
// Used by: draft_sync.go (the provider's copy of a draft), outbox.go (Send), imip.go (invitations and replies), notice.go (prepared mails and notices).
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"html"
	"net/mail"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	gomail "github.com/emersion/go-message/mail"

	"harbour/internal/itip"
)

// composeSpec is everything a message is built from.
type composeSpec struct {
	From, To, Cc, Bcc []mail.Address
	Subject           string
	Text, HTML        string
	MessageID         string // without brackets; "" makes a new one on the From domain
	InReplyTo         string
	References        []string
	Attachments       []attachmentData
	Calendar          []byte // the text/calendar part of an invitation or a reply
	Method            string
	KeepBcc           bool              // a draft's provider copy keeps Bcc; a sent message never shows it
	Extra             map[string]string // Auto-Submitted for notices
}

type attachmentData struct {
	Name, Type string
	Data       []byte
	// CID is set for a picture written into the HTML as cid:<CID>; it travels as a multipart/related part.
	CID string
}

// builtMessage is a message ready for the outbox: its bytes and the envelope.
type builtMessage struct {
	Raw       []byte
	MessageID string // with brackets
	From      string
	Rcpt      []string
	ToNames   []string
}

func domainOf(address string) string {
	if i := strings.LastIndex(address, "@"); i >= 0 && i+1 < len(address) {
		return address[i+1:]
	}
	return "harbour.invalid"
}

// newMessageID makes an id on the domain of the address.
func newMessageID(address string) string {
	domain := domainOf(address)
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b) + "@" + domain
}

func headerAddrs(as []mail.Address) []*gomail.Address {
	out := make([]*gomail.Address, 0, len(as))
	for i := range as {
		out = append(out, &gomail.Address{Name: as[i].Name, Address: as[i].Address})
	}
	return out
}

func wrapIDs(ids []string) string {
	var out []string
	for _, id := range ids {
		id = strings.Trim(strings.TrimSpace(id), "<>")
		if id != "" {
			out = append(out, "<"+id+">")
		}
	}
	return strings.Join(out, " ")
}

// compose writes the message of a spec.
func (s *Service) compose(sp composeSpec) (builtMessage, error) {
	if len(sp.From) != 1 {
		return builtMessage{}, fmt.Errorf("a message has one sender")
	}
	if sp.MessageID == "" {
		sp.MessageID = newMessageID(sp.From[0].Address)
	}
	var h gomail.Header
	h.SetDate(s.now())
	h.SetMessageID(strings.Trim(sp.MessageID, "<>"))
	h.SetAddressList("From", headerAddrs(sp.From))
	if len(sp.To) > 0 {
		h.SetAddressList("To", headerAddrs(sp.To))
	}
	if len(sp.Cc) > 0 {
		h.SetAddressList("Cc", headerAddrs(sp.Cc))
	}
	if sp.KeepBcc && len(sp.Bcc) > 0 {
		h.SetAddressList("Bcc", headerAddrs(sp.Bcc))
	}
	h.SetSubject(sp.Subject)
	if sp.InReplyTo != "" {
		h.Set("In-Reply-To", wrapIDs([]string{sp.InReplyTo}))
	}
	if refs := wrapIDs(sp.References); refs != "" {
		h.Set("References", refs)
	}
	for k, v := range sp.Extra {
		h.Set(k, v)
	}
	var buf bytes.Buffer
	if inline, files := splitInline(&sp); len(inline) > 0 {
		if err := writeRelated(&buf, h, sp, inline, files); err != nil {
			return builtMessage{}, err
		}
		return s.finish(sp, buf.Bytes()), nil
	}
	// Without attachments the message is multipart/alternative itself; with them, multipart/mixed around it.
	var mw *gomail.Writer
	var iw *gomail.InlineWriter
	var err error
	if len(sp.Attachments) == 0 {
		if iw, err = gomail.CreateInlineWriter(&buf, h); err != nil {
			return builtMessage{}, fmt.Errorf("start message: %w", err)
		}
	} else {
		if mw, err = gomail.CreateWriter(&buf, h); err != nil {
			return builtMessage{}, fmt.Errorf("start message: %w", err)
		}
		if iw, err = mw.CreateInline(); err != nil {
			return builtMessage{}, fmt.Errorf("start body: %w", err)
		}
	}
	part := func(ctype string, body string) error {
		var ph gomail.InlineHeader
		ph.Set("Content-Type", ctype)
		w, err := iw.CreatePart(ph)
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(body)); err != nil {
			return err
		}
		return w.Close()
	}
	if err := part("text/plain; charset=utf-8", sp.Text); err != nil {
		return builtMessage{}, fmt.Errorf("write text: %w", err)
	}
	if strings.TrimSpace(sp.HTML) != "" {
		if err := part("text/html; charset=utf-8", sp.HTML); err != nil {
			return builtMessage{}, fmt.Errorf("write html: %w", err)
		}
	}
	if len(sp.Calendar) > 0 {
		if err := part(itip.ContentType(sp.Method), string(sp.Calendar)); err != nil {
			return builtMessage{}, fmt.Errorf("write calendar: %w", err)
		}
	}
	if err := iw.Close(); err != nil {
		return builtMessage{}, fmt.Errorf("end body: %w", err)
	}
	for _, a := range sp.Attachments {
		var ah gomail.AttachmentHeader
		ah.Set("Content-Type", a.Type)
		ah.SetFilename(a.Name)
		w, err := mw.CreateAttachment(ah)
		if err != nil {
			return builtMessage{}, fmt.Errorf("attach %s: %w", a.Name, err)
		}
		if _, err := w.Write(a.Data); err != nil {
			return builtMessage{}, fmt.Errorf("attach %s: %w", a.Name, err)
		}
		if err := w.Close(); err != nil {
			return builtMessage{}, fmt.Errorf("attach %s: %w", a.Name, err)
		}
	}
	if mw != nil {
		if err := mw.Close(); err != nil {
			return builtMessage{}, fmt.Errorf("end message: %w", err)
		}
	}
	return s.finish(sp, buf.Bytes()), nil
}

// finish is the built message of a spec: its bytes and the envelope.
func (s *Service) finish(sp composeSpec, raw []byte) builtMessage {
	out := builtMessage{Raw: raw, MessageID: "<" + strings.Trim(sp.MessageID, "<>") + ">", From: sp.From[0].Address}
	seen := map[string]bool{}
	for _, list := range [][]mail.Address{sp.To, sp.Cc, sp.Bcc} {
		for _, a := range list {
			k := strings.ToLower(a.Address)
			if !seen[k] {
				seen[k] = true
				out.Rcpt = append(out.Rcpt, a.Address)
			}
		}
	}
	for _, a := range append(append([]mail.Address{}, sp.To...), sp.Cc...) {
		out.ToNames = append(out.ToNames, firstNonEmpty(a.Name, a.Address))
	}
	return out
}

// fromOf is the From address of an account: the owner's name on the account's address, or the Home mailbox's name.
func (s *Service) fromOf(acc *core.Record) mail.Address {
	name := strings.TrimSpace(acc.GetString("name"))
	if owner := acc.GetString("owner"); owner != "" && name == "" {
		if u, err := s.app.FindRecordById("users", owner); err == nil {
			name = u.GetString("name")
		}
	}
	return mail.Address{Name: name, Address: acc.GetString("address")}
}

// buildMessage builds a draft's message: for the provider's copy (forSend false: Bcc kept, an id of the draft's own) or
// to send (a new Message-ID, no Bcc header).
func (s *Service) buildMessage(d Draft, acc *core.Record, forSend bool) (builtMessage, error) {
	to, err := expandRecipients("to", d.To)
	if err != nil {
		return builtMessage{}, err
	}
	cc, err := expandRecipients("cc", d.Cc)
	if err != nil {
		return builtMessage{}, err
	}
	bcc, err := expandRecipients("bcc", d.Bcc)
	if err != nil {
		return builtMessage{}, err
	}
	from := s.fromOf(acc)
	if sa := s.senderFor(context.Background(), acc, d.From); !sa.Main {
		from = mail.Address{Name: sa.Name, Address: sa.Address}
	}
	sp := composeSpec{
		From: []mail.Address{from}, To: to, Cc: cc, Bcc: bcc, Subject: d.Subject, Text: d.Body.Text, HTML: d.Body.HTML,
		InReplyTo: d.InReplyTo, References: d.References, KeepBcc: !forSend,
	}
	if !forSend {
		sp.MessageID = "draft-" + d.ID + "@" + domainOf(acc.GetString("address"))
	}
	for _, a := range d.Attachments {
		data, err := s.readAttachment(d.ID, a)
		if err != nil {
			return builtMessage{}, err
		}
		at := attachmentData{Name: a.Name, Type: a.Type, Data: data}
		if a.Inline {
			at.CID = a.ID
		}
		sp.Attachments = append(sp.Attachments, at)
	}
	built, err := s.compose(sp)
	if err == nil && acc.GetString("protocol") != "jmap" {
		// The envelope sender stays the login: an SMTP server takes the From header of an alias as it is, but a
		// bounce address of another domain is often refused. JMAP names the Identity, so its envelope is the alias.
		built.From = acc.GetString("address")
	}
	return built, err
}

// htmlFromText turns plain text into paragraphs of escaped HTML.
func htmlFromText(text string) string {
	text = strings.ReplaceAll(strings.TrimSpace(text), "\r\n", "\n")
	if text == "" {
		return ""
	}
	var b strings.Builder
	for _, para := range strings.Split(text, "\n\n") {
		b.WriteString("<p>")
		b.WriteString(strings.ReplaceAll(html.EscapeString(strings.TrimSpace(para)), "\n", "<br>"))
		b.WriteString("</p>")
	}
	return b.String()
}
