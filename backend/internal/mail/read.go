// @file read.go
// @description The reader(docs/api/mail.md "Reading"): parses a whole RFC 5322 message with go-message, picks text/html over text/plain in multipart/alternative, collects attachments and inline parts with IMAP-style part numbers, limits nesting to 20, parts to 200 and the header to 2 MiB, and runs the sanitizer on every body part. ReadMessage is pure (no database, no network) so the hostile-mail corpus runs through exactly the code the endpoint uses.
// Used by: routes_read.go (the body and attachment endpoints), imgproxy.go (an image's URL is found by reading the message again), views.go (a thread's attachment lists), sanitize's hostile corpus test.
//
// Part numbers follow IMAP: a multipart's children are 1, 2, ...; a part inside a nested multipart is "2.1"; the
// body of a message/rfc822 part "3" is "3.1" (or "3.1", "3.2" when it is multipart). One walk numbers parts for the
// listing and for the download, so both always agree. A multipart entity without a usable boundary is shown as text.
package mail

import (
	"bytes"
	"io"
	"mime"
	"strconv"
	"strings"
	"unicode"

	"github.com/emersion/go-message"
	"github.com/emersion/go-message/charset"

	"harbour/internal/sanitize"
)

const (
	maxHeaderBytes = 2 << 20  // a header section over this is not parsed; the body is shown as text
	maxTextPart    = 8 << 20  // a text body is read up to this (the sanitizer cuts HTML at 2 MiB)
	maxPartBytes   = 64 << 20 // an attachment is counted and served up to this
)

// AttachmentView is one attachment in the API.
type AttachmentView struct {
	Part   string `json:"part"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Size   int64  `json:"size"`
	Inline bool   `json:"inline"`
}

// ReadOptions are the callbacks that turn images into URLs.
type ReadOptions struct {
	// ImageURL gives the URL of the n-th remote image of the message (counted across all its body parts, in order).
	// "" drops the image; nil drops every remote image.
	ImageURL func(n int, raw string) string
	// PartURL gives the URL of an inline part named by a cid: reference; "" drops the image. Nil drops them.
	PartURL func(part string) string
}

// Reading is a parsed message.
type Reading struct {
	Format      string // "html" when any body part is HTML, else "text"
	Result      sanitize.Result
	Attachments []AttachmentView
}

// Part is one leaf part with its bytes, for the download.
type Part struct {
	Name, Type string
	Data       []byte
}

type piece struct {
	html bool
	body []byte
}

type reader struct {
	parts int
	atts  []AttachmentView
	cids  map[string]string // lower-case Content-ID -> part number
	want  string            // part number to capture, "" for none
	got   *Part
}

// ReadMessage parses raw and sanitizes its body parts. It fails only when raw has no readable header at all.
func ReadMessage(raw []byte, opt ReadOptions) (*Reading, error) {
	r, pieces, err := parse(raw, "")
	if err != nil {
		return nil, err
	}
	out := &Reading{Format: "text", Attachments: r.atts}
	var texts []string
	for _, p := range pieces {
		var res sanitize.Result
		if p.html {
			out.Format = "html"
			base := len(out.Result.Images)
			o := sanitize.Options{CID: r.cidResolver(opt)}
			if opt.ImageURL != nil {
				o.ImageURL = func(n int, u string) string { return opt.ImageURL(base+n, u) }
			}
			res, _ = sanitize.HTML(p.body, o)
		} else {
			res = sanitize.PlainText(string(p.body))
		}
		out.Result.HTML += res.HTML
		texts = append(texts, res.Text)
		out.Result.Images = append(out.Result.Images, res.Images...)
		out.Result.Trackers.Pixels += res.Trackers.Pixels
		out.Result.Trackers.Links += res.Trackers.Links
		out.Result.Truncated = out.Result.Truncated || res.Truncated
		out.Result.Quoted = out.Result.Quoted || res.Quoted
	}
	out.Result.Text = strings.TrimSpace(strings.Join(texts, "\n"))
	return out, nil
}

// AttachmentList lists the attachments of raw without sanitizing anything.
func AttachmentList(raw []byte) []AttachmentView {
	r, _, err := parse(raw, "")
	if err != nil {
		return nil
	}
	return r.atts
}

// PartOf returns the leaf part with this number, or nil.
func PartOf(raw []byte, number string) *Part {
	if number == "" {
		return nil
	}
	r, _, err := parse(raw, number)
	if err != nil {
		return nil
	}
	return r.got
}

func (r *reader) cidResolver(opt ReadOptions) func(string) (string, bool) {
	if opt.PartURL == nil {
		return nil
	}
	return func(cid string) (string, bool) {
		part, ok := r.cids[strings.ToLower(strings.Trim(cid, "<> "))]
		if !ok {
			return "", false
		}
		u := opt.PartURL(part)
		return u, u != ""
	}
}

func parse(raw []byte, want string) (*reader, []piece, error) {
	raw = limitHeader(raw)
	e, err := message.Read(bytes.NewReader(raw))
	if e == nil {
		return nil, nil, err
	}
	r := &reader{cids: map[string]string{}, want: want}
	return r, r.walk(e, 0, "", "1"), nil
}

// limitHeader replaces a message whose header section is over the limit by one that shows its body as text.
func limitHeader(raw []byte) []byte {
	end := headerEnd(raw)
	if end >= 0 && end <= maxHeaderBytes {
		return raw
	}
	if end < 0 && len(raw) <= maxHeaderBytes {
		return raw
	}
	var body []byte
	if end >= 0 {
		body = raw[end:]
	}
	return append([]byte("Content-Type: text/plain; charset=utf-8\r\n\r\n"), body...)
}

// headerEnd is the offset just after the blank line that ends the header, or -1.
func headerEnd(raw []byte) int {
	a, b := bytes.Index(raw, []byte("\r\n\r\n")), bytes.Index(raw, []byte("\n\n"))
	switch {
	case a >= 0 && (b < 0 || a+4 <= b+2):
		return a + 4
	case b >= 0:
		return b + 2
	}
	return -1
}

// walk visits e. prefix numbers its children, self numbers e when it is a leaf. It returns the body parts to show.
func (r *reader) walk(e *message.Entity, depth int, prefix, self string) []piece {
	if depth > maxDepth || r.parts >= maxParts {
		return nil
	}
	r.parts++
	mt, params, _ := e.Header.ContentType()
	if mt == "" {
		mt = "text/plain"
	}
	if strings.HasPrefix(mt, "multipart/") {
		if params["boundary"] == "" {
			b, _ := io.ReadAll(io.LimitReader(e.Body, maxTextPart))
			return []piece{{false, b}}
		}
		return r.multipart(e, mt, depth, prefix)
	}
	disp, dparams, _ := e.Header.ContentDisposition()
	name := cleanName(firstNonEmpty(dparams["filename"], params["name"]))
	cid := strings.ToLower(strings.Trim(strings.TrimSpace(e.Header.Get("Content-Id")), "<>"))
	if cid != "" {
		r.cids[cid] = self
	}
	isText := mt == "text/html" || mt == "text/plain"
	asAttachment := disp == "attachment" || (name != "" && disp != "inline")
	if r.want != "" { // looking for one part's bytes: nothing else is read
		switch {
		case r.got != nil:
		case r.want == self:
			data, _ := io.ReadAll(io.LimitReader(e.Body, maxPartBytes))
			r.got = &Part{Name: nameOrDefault(name, mt), Type: mt, Data: data}
		case mt == "message/rfc822" && strings.HasPrefix(r.want, self+"."):
			if inner, _ := message.Read(e.Body); inner != nil {
				r.walk(inner, depth+1, self+".", self+".1")
			}
		}
		return nil
	}
	switch {
	case mt == "message/rfc822" && !asAttachment:
		inner, _ := message.Read(e.Body)
		if inner == nil {
			return nil
		}
		return r.walk(inner, depth+1, self+".", self+".1")
	case isText && !asAttachment:
		b, _ := io.ReadAll(io.LimitReader(e.Body, maxTextPart))
		return []piece{{mt == "text/html", b}}
	}
	n, _ := io.Copy(io.Discard, io.LimitReader(e.Body, maxPartBytes))
	r.atts = append(r.atts, AttachmentView{Part: self, Name: nameOrDefault(name, mt), Type: mt, Size: n,
		Inline: disp != "attachment" && (disp == "inline" || cid != "")})
	return nil
}

func (r *reader) multipart(e *message.Entity, mt string, depth int, prefix string) []piece {
	mr := e.MultipartReader()
	if mr == nil {
		return nil
	}
	var kids [][]piece
	for k := 1; k <= maxParts; k++ {
		p, err := mr.NextPart()
		if p == nil {
			_ = err
			break
		}
		self := prefix + strconv.Itoa(k)
		kids = append(kids, r.walk(p, depth+1, self+".", self))
	}
	if mt == "multipart/alternative" {
		var text []piece
		for _, k := range kids {
			for _, p := range k {
				if p.html {
					return []piece{p}
				}
				text = append(text, p)
			}
		}
		return text
	}
	var all []piece
	for _, k := range kids {
		all = append(all, k...)
	}
	return all
}

func firstNonEmpty(a ...string) string {
	for _, s := range a {
		if s != "" {
			return s
		}
	}
	return ""
}

var defaultNames = map[string]string{"message/rfc822": "message.eml", "text/calendar": "invite.ics", "text/plain": "text.txt", "text/html": "page.html"}

func nameOrDefault(name, mt string) string {
	if name != "" {
		return name
	}
	if n, ok := defaultNames[mt]; ok {
		return n
	}
	return "attachment"
}

// cleanName decodes a file name from a header and makes it safe to show and to offer for download: no bidirectional
// overrides (a name such as "gnp.pdf" written backwards to hide ".exe"), no control characters, no directories.
func cleanName(s string) string {
	if s == "" {
		return ""
	}
	if d, err := (&mime.WordDecoder{CharsetReader: charset.Reader}).DecodeHeader(s); err == nil {
		s = d
	}
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069, r == 0x200E, r == 0x200F, r == 0x061C,
			r >= 0x200B && r <= 0x200D, r == 0xFEFF:
			return -1
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimSpace(strings.ToValidUTF8(s, ""))
	if rs := []rune(s); len(rs) > 200 {
		s = string(rs[:200])
	}
	return s
}
