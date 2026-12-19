// @file parse.go
// @description Reads a stored RFC 5322 message into the properties JMAP's Email object shows: addresses, subject, dates, ids, a preview, the list headers and the body structure with each part's Content-Type header.
// Used by: methods.go (Email/get, Email/query's text filter).
package jmapfake

import (
	"bufio"
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"net/textproto"
	"regexp"
	"strings"
	"time"

	"github.com/emersion/go-message/charset"
)

var idRe = regexp.MustCompile(`<([^<>\s]+)>`)

type addr struct {
	Name  *string `json:"name"`
	Email string  `json:"email"`
}

type part struct {
	Type        string
	Name        string
	Disposition *string
	ContentType string
	SubParts    []part
}

type parsed struct {
	Subject                          string
	Sent                             *time.Time
	MessageID, InReplyTo, References []string
	From, To, Cc, ReplyTo            []addr
	Preview                          string
	HasAttachment                    bool
	Body                             part
	Headers                          mail.Header
}

var wordDecoder = &mime.WordDecoder{CharsetReader: charset.Reader}

func decode(s string) string {
	if d, err := wordDecoder.DecodeHeader(s); err == nil {
		return d
	}
	return s
}

func ids(v string) []string {
	var out []string
	for _, m := range idRe.FindAllStringSubmatch(v, -1) {
		out = append(out, m[1])
	}
	return out
}

func addrs(h mail.Header, key string) []addr {
	list, err := h.AddressList(key)
	if err != nil {
		return nil
	}
	out := make([]addr, 0, len(list))
	for _, a := range list {
		var name *string
		if n := decode(a.Name); n != "" {
			name = &n
		}
		out = append(out, addr{Name: name, Email: a.Address})
	}
	return out
}

func parse(raw []byte) parsed {
	var p parsed
	msg, err := mail.ReadMessage(bufio.NewReader(bytes.NewReader(raw)))
	if err != nil {
		p.Body = part{Type: "text/plain"}
		return p
	}
	h := msg.Header
	p.Headers = h
	p.Subject = decode(h.Get("Subject"))
	if d, err := h.Date(); err == nil {
		p.Sent = &d
	}
	p.MessageID, p.References = ids(h.Get("Message-Id")), ids(h.Get("References"))
	p.InReplyTo = ids(h.Get("In-Reply-To"))
	p.From, p.To, p.Cc, p.ReplyTo = addrs(h, "From"), addrs(h, "To"), addrs(h, "Cc"), addrs(h, "Reply-To")
	body, _ := io.ReadAll(io.LimitReader(msg.Body, 1<<20))
	p.Body = walk(textproto.MIMEHeader(h), body, 0)
	p.HasAttachment = hasAttachment(p.Body)
	p.Preview = preview(raw)
	return p
}

// walk reads one MIME entity; depth stops a hostile nesting.
func walk(h textproto.MIMEHeader, body []byte, depth int) part {
	ct := h.Get("Content-Type")
	mt, params, err := mime.ParseMediaType(ct)
	if err != nil || mt == "" {
		mt = "text/plain"
	}
	p := part{Type: strings.ToLower(mt), ContentType: ct}
	if d, _, err := mime.ParseMediaType(h.Get("Content-Disposition")); err == nil && d != "" {
		d = strings.ToLower(d)
		p.Disposition = &d
	}
	if _, dp, err := mime.ParseMediaType(h.Get("Content-Disposition")); err == nil && dp["filename"] != "" {
		p.Name = dp["filename"]
	} else {
		p.Name = params["name"]
	}
	if strings.HasPrefix(p.Type, "multipart/") && params["boundary"] != "" && depth < 10 {
		mr := multipart.NewReader(bytes.NewReader(body), params["boundary"])
		for {
			sub, err := mr.NextRawPart()
			if err != nil {
				break
			}
			b, _ := io.ReadAll(sub)
			p.SubParts = append(p.SubParts, walk(sub.Header, b, depth+1))
		}
	}
	return p
}

func hasAttachment(p part) bool {
	if p.Disposition != nil && *p.Disposition == "attachment" {
		return true
	}
	for _, s := range p.SubParts {
		if hasAttachment(s) {
			return true
		}
	}
	return false
}

// preview is the first 256 characters of the text after the header, in one line.
func preview(raw []byte) string {
	_, body, _ := bytes.Cut(raw, []byte("\r\n\r\n"))
	s := strings.Join(strings.Fields(string(body)), " ")
	if len(s) > 256 {
		s = s[:256]
	}
	return s
}
