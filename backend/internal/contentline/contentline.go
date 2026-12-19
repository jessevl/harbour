// @file contentline.go
// @description Lossless parser for RFC 5545 and RFC 6350 content lines: types, Parse and the limits.
// Used by: internal/calstore and its ical and vcard packages, internal/recur, internal/visibility, internal/dav.
//
// Why a layer of our own: the stored text of an object is the truth (data rule), and every write must leave the lines
// a client did not touch byte for byte as they were. go-ical sorts properties and does not fold; go-vcard unescapes
// before splitting structured values. A Line therefore keeps the exact bytes it was read from (folding, line endings
// and blank lines before it included) and Bytes() writes those bytes back while the line is unchanged.
package contentline

import (
	"errors"
	"fmt"
	"strings"
)

// Limits on what Parse accepts.
const (
	MaxSize  = 1 << 20 // bytes of input
	MaxLines = 10_000  // logical lines
	MaxDepth = 8       // nesting of components
)

// Param is one parameter of a line. Values are unquoted.
type Param struct {
	Name   string // upper-cased
	Values []string
}

// Line is one logical content line (after unfolding).
type Line struct {
	Group  string // vCard "item1." prefix without the dot; "" otherwise
	Name   string // upper-cased
	Params []Param
	Value  string // raw value text: never unescaped here
	raw    []byte // the line exactly as read, folding, line endings and preceding blank lines included; nil for new lines
	snap   string // the fields as parsed, to notice edits made through the exported fields
}

// Component is a BEGIN/END block.
type Component struct {
	Name       string // VCALENDAR, VEVENT, VALARM, VTIMEZONE, STANDARD, VCARD, ...
	Lines      []*Line
	Children   []*Component
	begin, end []byte // raw BEGIN and END lines (blank lines before them included); nil for new components
	at         int    // as a child: the number of the parent's Lines written before it
	tail       []byte // top level only: what follows the END line (blank lines)
}

// Parse reads exactly one top-level component. It accepts CRLF and bare LF line endings, folds introduced by a space
// or a tab, and a fold inside a UTF-8 sequence. Bytes() of the result equals the input.
func Parse(data []byte) (*Component, error) {
	if len(data) > MaxSize {
		return nil, fmt.Errorf("contentline: input is %d bytes, over the %d byte limit", len(data), MaxSize)
	}
	var (
		stack      []*Component
		top        *Component
		pos        int
		blankStart = -1
		lines      int
	)
	for pos < len(data) {
		start := pos
		content, next := physical(data, pos)
		if len(content) == 0 && blankStart < 0 {
			blankStart = start
		}
		if len(content) == 0 {
			pos = next
			continue
		}
		// Unfold: following physical lines that start with a space or a tab belong to this one.
		var unf []byte
		unfolded := false
		first := content
		for next < len(data) && (data[next] == ' ' || data[next] == '\t') {
			if !unfolded {
				unf = append(unf, first...)
				unfolded = true
			}
			var c []byte
			c, next = physical(data, next)
			unf = append(unf, c[1:]...)
		}
		if !unfolded {
			unf = first
		}
		rawStart := start
		if blankStart >= 0 {
			rawStart = blankStart
			blankStart = -1
		}
		raw := data[rawStart:next]
		pos = next

		lines++
		if lines > MaxLines {
			return nil, fmt.Errorf("contentline: more than %d lines", MaxLines)
		}
		l, err := parseLine(string(unf))
		if err != nil {
			return nil, fmt.Errorf("contentline: line %d: %w", lines, err)
		}
		l.raw = raw
		l.snap = l.snapshot()

		switch {
		case l.Group == "" && l.Name == "BEGIN" && len(l.Params) == 0:
			if top != nil && len(stack) == 0 {
				return nil, errors.New("contentline: more than one top-level component")
			}
			if len(stack) >= MaxDepth {
				return nil, fmt.Errorf("contentline: components nested deeper than %d", MaxDepth)
			}
			name := strings.ToUpper(strings.TrimSpace(l.Value))
			if name == "" {
				return nil, fmt.Errorf("contentline: line %d: BEGIN without a name", lines)
			}
			c := &Component{Name: name, begin: raw}
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				c.at = len(parent.Lines)
				parent.Children = append(parent.Children, c)
			} else {
				top = c
			}
			stack = append(stack, c)
		case l.Group == "" && l.Name == "END" && len(l.Params) == 0:
			if len(stack) == 0 {
				return nil, fmt.Errorf("contentline: line %d: END without BEGIN", lines)
			}
			cur := stack[len(stack)-1]
			if !strings.EqualFold(strings.TrimSpace(l.Value), cur.Name) {
				return nil, fmt.Errorf("contentline: line %d: END:%s closes BEGIN:%s", lines, l.Value, cur.Name)
			}
			cur.end = raw
			stack = stack[:len(stack)-1]
		default:
			if len(stack) == 0 {
				if top == nil {
					return nil, fmt.Errorf("contentline: line %d: content before BEGIN", lines)
				}
				return nil, fmt.Errorf("contentline: line %d: content after END", lines)
			}
			cur := stack[len(stack)-1]
			cur.Lines = append(cur.Lines, l)
		}
	}
	if top == nil {
		return nil, errors.New("contentline: no component")
	}
	if len(stack) > 0 {
		return nil, fmt.Errorf("contentline: %s is not closed", stack[len(stack)-1].Name)
	}
	if blankStart >= 0 {
		top.tail = data[blankStart:]
	}
	return top, nil
}

// physical returns the content of the physical line at pos (without CRLF or LF) and the start of the next one.
func physical(data []byte, pos int) (content []byte, next int) {
	end := pos
	for end < len(data) && data[end] != '\n' {
		end++
	}
	next = end
	if end < len(data) {
		next = end + 1
	}
	if end > pos && data[end-1] == '\r' && end < len(data) {
		end--
	}
	return data[pos:end], next
}

// parseLine splits an unfolded line into group, name, parameters and value.
func parseLine(s string) (*Line, error) {
	i := 0
	for i < len(s) && s[i] != ';' && s[i] != ':' {
		i++
	}
	if i == len(s) {
		return nil, errors.New("no colon in line")
	}
	name := s[:i]
	if name == "" || strings.ContainsAny(name, "\"") {
		return nil, fmt.Errorf("bad property name %q", name)
	}
	l := &Line{}
	if dot := strings.IndexByte(name, '.'); dot > 0 && dot < len(name)-1 {
		l.Group, name = name[:dot], name[dot+1:]
	}
	l.Name = strings.ToUpper(name)

	for i < len(s) && s[i] == ';' {
		i++
		j := i
		for j < len(s) && s[j] != '=' && s[j] != ';' && s[j] != ':' {
			j++
		}
		pname := s[i:j]
		i = j
		if i < len(s) && s[i] == '=' {
			i++
			p := Param{Name: strings.ToUpper(pname)}
			for {
				var v strings.Builder
				for i < len(s) && s[i] != ',' && s[i] != ';' && s[i] != ':' {
					if s[i] == '"' {
						end := strings.IndexByte(s[i+1:], '"')
						if end < 0 {
							return nil, errors.New("unterminated quoted parameter value")
						}
						v.WriteString(s[i+1 : i+1+end])
						i += end + 2
						continue
					}
					v.WriteByte(s[i])
					i++
				}
				p.Values = append(p.Values, v.String())
				if i < len(s) && s[i] == ',' {
					i++
					continue
				}
				break
			}
			if p.Name != "" {
				l.Params = append(l.Params, p)
			}
		} else if pname != "" {
			// vCard 2.1 style bare parameter (TEL;CELL:...): read as TYPE.
			l.Params = append(l.Params, Param{Name: "TYPE", Values: []string{pname}})
		}
	}
	if i >= len(s) || s[i] != ':' {
		return nil, errors.New("no colon after parameters")
	}
	l.Value = s[i+1:]
	return l, nil
}

// snapshot is a string of the fields a parse produces, to compare against later edits.
func (l *Line) snapshot() string {
	var b strings.Builder
	b.WriteString(l.Group)
	b.WriteByte(0)
	b.WriteString(l.Name)
	b.WriteByte(0)
	b.WriteString(l.Value)
	for _, p := range l.Params {
		b.WriteByte(0)
		b.WriteString(p.Name)
		for _, v := range p.Values {
			b.WriteByte(1)
			b.WriteString(v)
		}
	}
	return b.String()
}
