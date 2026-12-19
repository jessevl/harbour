// @file component.go
// @description Reading and editing a parsed tree: lookups, in-place replacement, adding and removing lines and children, and text values.
// Used by: calstore/ical, calstore/vcard, recur, visibility, dav.
package contentline

import (
	"strings"
)

// Get returns the first line with that name (compared without case), or nil.
func (c *Component) Get(name string) *Line {
	for _, l := range c.Lines {
		if strings.EqualFold(l.Name, name) {
			return l
		}
	}
	return nil
}

// All returns every line with that name, in order.
func (c *Component) All(name string) []*Line {
	var out []*Line
	for _, l := range c.Lines {
		if strings.EqualFold(l.Name, name) {
			out = append(out, l)
		}
	}
	return out
}

// Find returns the direct children with that name.
func (c *Component) Find(name string) []*Component {
	var out []*Component
	for _, ch := range c.Children {
		if strings.EqualFold(ch.Name, name) {
			out = append(out, ch)
		}
	}
	return out
}

// Set replaces the first line of that name in place, or adds the line when there is none.
func (c *Component) Set(l *Line) {
	for i, old := range c.Lines {
		if strings.EqualFold(old.Name, l.Name) {
			c.Lines[i] = l
			return
		}
	}
	c.Add(l)
}

// Add puts the line after the last line of the same name, else before the first child, else at the end.
func (c *Component) Add(l *Line) {
	k := len(c.Lines)
	idx := -1
	for i, old := range c.Lines {
		if strings.EqualFold(old.Name, l.Name) {
			idx = i
		}
	}
	switch {
	case idx >= 0:
		k = idx + 1
	case len(c.Children) > 0 && c.Children[0].at < k:
		k = c.Children[0].at
	}
	c.insertLine(k, l)
}

func (c *Component) insertLine(k int, l *Line) {
	c.Lines = append(c.Lines, nil)
	copy(c.Lines[k+1:], c.Lines[k:])
	c.Lines[k] = l
	for _, ch := range c.Children {
		if ch.at >= k {
			ch.at++
		}
	}
}

// Remove deletes the lines for which match is true and returns how many went.
func (c *Component) Remove(match func(*Line) bool) int {
	kept := make([]*Line, 0, len(c.Lines))
	before := make([]int, len(c.Lines)+1) // before[i]: lines kept among the first i
	for i, l := range c.Lines {
		before[i] = len(kept)
		if !match(l) {
			kept = append(kept, l)
		}
	}
	before[len(c.Lines)] = len(kept)
	removed := len(c.Lines) - len(kept)
	if removed == 0 {
		return 0
	}
	for _, ch := range c.Children {
		ch.at = before[ch.at]
	}
	c.Lines = kept
	return removed
}

// AddChild appends a child after the existing ones and after the lines.
func (c *Component) AddChild(ch *Component) {
	ch.at = len(c.Lines)
	c.Children = append(c.Children, ch)
}

// AddChildAfter puts ch right after prev (which must be a child), or appends it when prev is not found.
func (c *Component) AddChildAfter(prev, ch *Component) {
	for i, x := range c.Children {
		if x == prev {
			ch.at = prev.at
			c.Children = append(c.Children, nil)
			copy(c.Children[i+2:], c.Children[i+1:])
			c.Children[i+1] = ch
			return
		}
	}
	c.AddChild(ch)
}

// RemoveChild deletes a direct child.
func (c *Component) RemoveChild(ch *Component) bool {
	for i, x := range c.Children {
		if x == ch {
			c.Children = append(c.Children[:i], c.Children[i+1:]...)
			return true
		}
	}
	return false
}

// Clone copies the component with its lines and children. Unchanged lines keep their raw bytes.
func (c *Component) Clone() *Component {
	out := &Component{Name: c.Name, begin: c.begin, end: c.end, at: c.at, tail: c.tail}
	out.Lines = make([]*Line, len(c.Lines))
	for i, l := range c.Lines {
		out.Lines[i] = l.Clone()
	}
	out.Children = make([]*Component, len(c.Children))
	for i, ch := range c.Children {
		out.Children[i] = ch.Clone()
	}
	return out
}

// NewComponent makes an empty component to fill and add with AddChild.
func NewComponent(name string) *Component {
	return &Component{Name: strings.ToUpper(name)}
}

// Clone copies the line, raw bytes included.
func (l *Line) Clone() *Line {
	out := *l
	out.Params = make([]Param, len(l.Params))
	for i, p := range l.Params {
		out.Params[i] = Param{Name: p.Name, Values: append([]string(nil), p.Values...)}
	}
	return &out
}

// NewLine makes a line with a raw value, for the caller to escape.
func NewLine(name, value string) *Line {
	return &Line{Name: strings.ToUpper(name), Value: value}
}

// NewTextLine makes a line whose value is TEXT, escaped.
func NewTextLine(name, text string) *Line {
	return &Line{Name: strings.ToUpper(name), Value: Escape(text)}
}

// SetValue replaces the raw value; the line is rewritten (and refolded) when written.
func (l *Line) SetValue(v string) { l.Value = v }

// SetText replaces the value with escaped text.
func (l *Line) SetText(text string) { l.Value = Escape(text) }

// Param returns the first value of the parameter, and whether the line has it.
func (l *Line) Param(name string) (string, bool) {
	for _, p := range l.Params {
		if strings.EqualFold(p.Name, name) {
			if len(p.Values) == 0 {
				return "", true
			}
			return p.Values[0], true
		}
	}
	return "", false
}

// ParamValues returns every value of the parameter.
func (l *Line) ParamValues(name string) []string {
	for _, p := range l.Params {
		if strings.EqualFold(p.Name, name) {
			return p.Values
		}
	}
	return nil
}

// SetParam sets a parameter in place, or adds it. With no values it removes the parameter.
func (l *Line) SetParam(name string, values ...string) {
	name = strings.ToUpper(name)
	first := -1
	kept := make([]Param, 0, len(l.Params)+1)
	for _, p := range l.Params {
		if p.Name != name {
			kept = append(kept, p)
			continue
		}
		// A parameter may be written twice (TYPE=CELL;TYPE=VOICE): the first spot takes the new values, the rest go.
		if first < 0 && len(values) > 0 {
			first = len(kept)
			kept = append(kept, Param{Name: name, Values: append([]string(nil), values...)})
		}
	}
	if first < 0 && len(values) > 0 {
		kept = append(kept, Param{Name: name, Values: append([]string(nil), values...)})
	}
	l.Params = kept
}

// RemoveParam deletes a parameter.
func (l *Line) RemoveParam(name string) { l.SetParam(name) }

// Text returns the value as TEXT: \\ \; \, and \n unescaped.
func (l *Line) Text() string { return Unescape(l.Value) }

// TextList splits the value on commas that are not escaped and unescapes each part.
func (l *Line) TextList() []string {
	parts := SplitEscaped(l.Value, ',')
	for i, p := range parts {
		parts[i] = Unescape(p)
	}
	return parts
}

// SplitEscaped splits s on sep, skipping separators that follow a backslash. The parts keep their escapes.
func SplitEscaped(s string, sep byte) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case sep:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// Escape writes text as a TEXT value.
func Escape(text string) string {
	if !strings.ContainsAny(text, "\\;,\r\n") {
		return text
	}
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		switch ch := text[i]; ch {
		case '\\', ';', ',':
			b.WriteByte('\\')
			b.WriteByte(ch)
		case '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			b.WriteString(`\n`)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteByte(ch)
		}
	}
	return b.String()
}

// Unescape reads a TEXT value. A backslash before any other character stays as written.
func Unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case '\\', ';', ',':
			b.WriteByte(s[i])
		case 'n', 'N':
			b.WriteByte('\n')
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
