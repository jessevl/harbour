// @file envelope.go
// @description envelope: reads the index data of a stored message (subject, addresses, ids, list headers, attachments, the iMIP method) from its headers, the way a server's ENVELOPE and BODYSTRUCTURE would give it.
// Used by: source.go (Sync, Search).
package memsrc

import (
	"bufio"
	"bytes"
	"mime"
	"net/mail"
	"regexp"
	"strings"

	"github.com/emersion/go-message/charset"

	"harbour/internal/mailsrc"
)

var (
	calendarRe   = regexp.MustCompile(`(?i)content-type:\s*text/calendar[^\r\n]*?method=["']?([A-Za-z]+)`)
	calendarAny  = regexp.MustCompile(`(?i)content-type:\s*text/calendar`)
	calendarFile = regexp.MustCompile(`(?i)(?:content-type|content-disposition):[^\r\n]*name\*?="?[^"\r\n;]*\.ics\b`)
	attachmentRe = regexp.MustCompile(`(?i)content-disposition:\s*attachment`)
	idRe         = regexp.MustCompile(`<[^<>\s]+>`)
)

// envelope reads the index data of a message from its headers.
func envelope(f *folder, m *message) mailsrc.Envelope {
	e := mailsrc.Envelope{ID: id(f, m.uid), UID: m.uid, Flags: m.flags, Size: int64(len(m.raw)), Date: m.arrived, Headers: map[string]string{}}
	msg, err := mail.ReadMessage(bufio.NewReader(bytes.NewReader(m.raw)))
	if err != nil {
		return e
	}
	dec := &mime.WordDecoder{CharsetReader: charset.Reader}
	h := msg.Header
	if s, err := dec.DecodeHeader(h.Get("Subject")); err == nil {
		e.Subject = s
	} else {
		e.Subject = h.Get("Subject")
	}
	if d, err := h.Date(); err == nil {
		e.Date = d
	}
	e.MessageID = strings.TrimSpace(h.Get("Message-Id"))
	e.References = idRe.FindAllString(h.Get("References"), -1)
	if ids := idRe.FindAllString(h.Get("In-Reply-To"), 1); len(ids) > 0 {
		e.InReplyTo = ids[0]
	}
	if l := addresses(h, "From", dec); len(l) > 0 {
		e.From = l[0]
	}
	e.To, e.Cc, e.ReplyTo = addresses(h, "To", dec), addresses(h, "Cc", dec), addresses(h, "Reply-To", dec)
	for _, k := range []string{"List-Id", "List-Unsubscribe", "Precedence", "Auto-Submitted"} {
		if v := strings.TrimSpace(h.Get(k)); v != "" {
			e.Headers[k] = v
		}
	}
	e.HasAttachments = attachmentRe.Match(m.raw)
	if sm := calendarRe.FindSubmatch(m.raw); sm != nil {
		e.Calendar = strings.ToUpper(string(sm[1]))
	} else if calendarAny.Match(m.raw) || calendarFile.Match(m.raw) {
		e.Calendar = "PUBLISH"
	}
	return e
}

func addresses(h mail.Header, key string, dec *mime.WordDecoder) []mailsrc.Address {
	list, err := h.AddressList(key)
	if err != nil {
		return nil
	}
	out := make([]mailsrc.Address, 0, len(list))
	for _, a := range list {
		name, _ := dec.DecodeHeader(a.Name)
		out = append(out, mailsrc.Address{Name: name, Email: strings.ToLower(a.Address)})
	}
	return out
}
