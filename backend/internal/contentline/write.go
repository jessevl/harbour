// @file write.go
// @description Writing content lines: unchanged lines byte for byte, changed ones encoded and folded at 75 octets.
// Used by: everything that stores or serves an object (calstore, dav, visibility).
package contentline

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"
)

// foldWidth is the longest physical line RFC 5545 §3.1 asks for, in octets and without the CRLF.
const foldWidth = 75

// Bytes writes the component. Lines, BEGIN and END lines that are unchanged come out exactly as they were read;
// changed and new ones are encoded with CRLF and folded at 75 octets, never inside a UTF-8 sequence.
func (c *Component) Bytes() []byte {
	var b bytes.Buffer
	c.write(&b)
	return b.Bytes()
}

func (c *Component) write(b *bytes.Buffer) {
	if c.begin != nil {
		b.Write(c.begin)
	} else {
		b.WriteString("BEGIN:" + c.Name + "\r\n")
	}
	ci := 0
	for i := 0; i <= len(c.Lines); i++ {
		for ci < len(c.Children) && c.Children[ci].at <= i {
			c.Children[ci].write(b)
			ci++
		}
		if i < len(c.Lines) {
			c.Lines[i].write(b)
		}
	}
	for ; ci < len(c.Children); ci++ {
		c.Children[ci].write(b)
	}
	if c.end != nil {
		b.Write(c.end)
	} else {
		b.WriteString("END:" + c.Name + "\r\n")
	}
	b.Write(c.tail)
}

func (l *Line) write(b *bytes.Buffer) {
	if !l.Changed() {
		b.Write(l.raw)
		return
	}
	b.Write(fold(l.encode()))
}

// Changed reports whether the line differs from the bytes it was read from: new, edited through a method, or
// edited through its exported fields.
func (l *Line) Changed() bool {
	return l.raw == nil || l.snap != l.snapshot()
}

// encode writes the line unfolded, without a line ending. Line breaks in the value would corrupt the object, so they
// are written as the escape \n; a quote inside a parameter value is dropped (Check reports it first).
func (l *Line) encode() []byte {
	var b strings.Builder
	if l.Group != "" {
		b.WriteString(l.Group)
		b.WriteByte('.')
	}
	b.WriteString(l.Name)
	for _, p := range l.Params {
		if p.Name == "" {
			continue
		}
		b.WriteByte(';')
		b.WriteString(p.Name)
		b.WriteByte('=')
		for i, v := range p.Values {
			if i > 0 {
				b.WriteByte(',')
			}
			v = strings.ReplaceAll(v, `"`, "")
			v = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(v)
			if strings.ContainsAny(v, ":;, ") {
				b.WriteByte('"')
				b.WriteString(v)
				b.WriteByte('"')
			} else {
				b.WriteString(v)
			}
		}
	}
	b.WriteByte(':')
	b.WriteString(strings.NewReplacer("\r\n", `\n`, "\n", `\n`, "\r", `\n`).Replace(l.Value))
	return []byte(b.String())
}

// fold splits content into physical lines of at most 75 octets (the continuation's leading space included),
// ending each with CRLF.
func fold(content []byte) []byte {
	var out bytes.Buffer
	limit := foldWidth
	for len(content) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(content[cut]) {
			cut--
		}
		if cut == 0 {
			cut = limit // not UTF-8 at all: cut anyway
		}
		out.Write(content[:cut])
		out.WriteString("\r\n ")
		content = content[cut:]
		limit = foldWidth - 1
	}
	out.Write(content)
	out.WriteString("\r\n")
	return out.Bytes()
}

// Check reports what would corrupt the object when written: a quote inside a parameter value (neither RFC allows
// one, and Harbour never escapes it), an empty name, a line break in a name or parameter.
func (c *Component) Check() error {
	for _, l := range c.Lines {
		if l.Name == "" || strings.ContainsAny(l.Name+l.Group, ":;\r\n \"") {
			return fmt.Errorf("contentline: bad property name %q", l.Name)
		}
		for _, p := range l.Params {
			if strings.ContainsAny(p.Name, "\r\n:;,=\" ") {
				return fmt.Errorf("contentline: %s: bad parameter name %q", l.Name, p.Name)
			}
			for _, v := range p.Values {
				if strings.ContainsAny(v, "\"\r\n") {
					return fmt.Errorf("contentline: %s;%s: a parameter value may not hold a quote or a line break", l.Name, p.Name)
				}
			}
		}
	}
	for _, ch := range c.Children {
		if err := ch.Check(); err != nil {
			return err
		}
	}
	return nil
}

// Normalize drops a UTF-8 byte-order mark and turns bare LF line endings into CRLF, and makes sure the text ends
// with a line ending. The store calls it before Parse (Parse itself keeps whatever it is given).
func Normalize(data []byte) []byte {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	out := make([]byte, 0, len(data)+len(data)/40+2)
	for i, ch := range data {
		if ch == '\n' && (i == 0 || data[i-1] != '\r') {
			out = append(out, '\r')
		}
		out = append(out, ch)
	}
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\r', '\n')
	}
	return out
}
