// @file bodytext.go
// @description bodyText: the readable text of a whole RFC 5322 message (the text/plain part, else the HTML as text) for the snippet, the cached-word hashes and the "asks something" test; and snippetOf, the first 200 characters of its unquoted text.
// Used by: cache.go (terms), worker.go (fetch ahead).
//
// This is the index's own light reader. The reader the person sees (sanitized HTML, attachments, images) is read.go;
// nothing here is shown. Nesting is limited to 20 and parts to 200, as there, and each part's text to 1 MiB.
package mail

import (
	"bytes"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/emersion/go-message"
	_ "github.com/emersion/go-message/charset" // registers the charset reader
	"golang.org/x/net/html"
)

const (
	maxPartText = 1 << 20
	maxDepth    = 20
	maxParts    = 200
)

type textParts struct {
	plain, html strings.Builder
	parts       int
}

// bodyText returns the text of a raw message.
func bodyText(raw []byte) string {
	e, err := message.Read(bytes.NewReader(raw))
	if err != nil && !message.IsUnknownCharset(err) && !message.IsUnknownEncoding(err) {
		return ""
	}
	if e == nil {
		return ""
	}
	var tp textParts
	tp.walk(e, 0)
	if s := strings.TrimSpace(tp.plain.String()); s != "" {
		return s
	}
	return strings.TrimSpace(htmlToText(tp.html.String()))
}

func (tp *textParts) walk(e *message.Entity, depth int) {
	if depth > maxDepth || tp.parts > maxParts {
		return
	}
	tp.parts++
	if disp, _, _ := e.Header.ContentDisposition(); disp == "attachment" {
		return
	}
	if mr := e.MultipartReader(); mr != nil {
		for {
			p, err := mr.NextPart()
			if err != nil && p == nil {
				return
			}
			if p != nil {
				tp.walk(p, depth+1)
			}
		}
	}
	mt, _, _ := e.Header.ContentType()
	var dst *strings.Builder
	switch mt {
	case "text/plain", "":
		dst = &tp.plain
	case "text/html":
		dst = &tp.html
	default:
		return
	}
	b, _ := io.ReadAll(io.LimitReader(e.Body, maxPartText))
	if dst.Len() > 0 {
		dst.WriteString("\n\n")
	}
	dst.Write(bytes.ToValidUTF8(b, nil))
}

// htmlToText turns HTML into text: tags dropped, block elements as line breaks, scripts and styles skipped.
func htmlToText(src string) string {
	var b strings.Builder
	z := html.NewTokenizer(strings.NewReader(src))
	skip := 0
	for {
		switch z.Next() {
		case html.ErrorToken:
			return b.String()
		case html.TextToken:
			if skip == 0 {
				b.Write(z.Text())
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "script", "style", "head":
				skip++
			case "br", "p", "div", "tr", "li", "h1", "h2", "h3", "h4", "table", "blockquote":
				b.WriteByte('\n')
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "script", "style", "head":
				if skip > 0 {
					skip--
				}
			case "p", "div", "tr", "li", "table", "blockquote":
				b.WriteByte('\n')
			}
		}
	}
}

// snippetOf is the first 200 characters of the message's own text: quoted lines and what follows a reply header are
// left out and white space is collapsed.
func snippetOf(text string) string {
	s := ownText(text)
	if utf8.RuneCountInString(s) <= 200 {
		return s
	}
	r := []rune(s)
	return string(r[:200])
}

// ownText is the message's own text on one line: quoted lines, what follows a reply header and the signature are left
// out and white space is collapsed.
func ownText(text string) string {
	var kept []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		t := strings.TrimSpace(line)
		if quoteHeaderRe.MatchString(t) || t == "--" {
			break
		}
		if t == "" || strings.HasPrefix(t, ">") {
			continue
		}
		kept = append(kept, t)
	}
	return strings.Join(strings.Fields(strings.Join(kept, " ")), " ")
}
