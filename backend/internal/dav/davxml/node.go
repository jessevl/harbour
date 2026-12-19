// @file node.go
// @description The XML tree of the DAV layer: Elem, Parse, Marshal, Document and the multistatus builder. Namespaces are resolved on input and written with the fixed prefixes of dav.md (D, C, CR, CS, A).
// Used by: internal/dav.
//
// Design: go-webdav's server elements are not used. Requests are small and shaped by the clients, so a
// generic tree with namespace-resolved names is the whole parser; the answers are built from the same tree, which lets a
// dead property that a phone set with PROPPATCH be stored as text and written back unchanged. The element names and
// namespaces follow go-webdav@v0.7.0:internal/elements.go (MIT, Copyright (c) 2018 Simon Ser and contributors).
package davxml

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Namespaces.
const (
	NSDAV       = "DAV:"
	NSCalDAV    = "urn:ietf:params:xml:ns:caldav"
	NSCardDAV   = "urn:ietf:params:xml:ns:carddav"
	NSCalServer = "http://calendarserver.org/ns/"
	NSApple     = "http://apple.com/ns/ical/"

	maxDepth    = 64
	maxElements = 100_000
)

var knownPrefixes = map[string]string{NSDAV: "D", NSCalDAV: "C", NSCardDAV: "CR", NSCalServer: "CS", NSApple: "A"}

// Name is a namespace-qualified element or attribute name.
type Name = xml.Name

// D builds a name in the DAV: namespace.
func D(local string) Name { return Name{Space: NSDAV, Local: local} }

// C builds a name in the CalDAV namespace.
func C(local string) Name { return Name{Space: NSCalDAV, Local: local} }

// CR builds a name in the CardDAV namespace.
func CR(local string) Name { return Name{Space: NSCardDAV, Local: local} }

// CS builds a name in the CalendarServer namespace.
func CS(local string) Name { return Name{Space: NSCalServer, Local: local} }

// A builds a name in Apple's iCal namespace.
func A(local string) Name { return Name{Space: NSApple, Local: local} }

// Attr is one attribute.
type Attr struct {
	Name  Name
	Value string
}

// Elem is an element. Text holds the character data of a leaf; an element with children ignores it.
type Elem struct {
	Name  Name
	Attrs []Attr
	Text  string
	Kids  []*Elem
}

// El builds an element with children.
func El(name Name, kids ...*Elem) *Elem { return &Elem{Name: name, Kids: kids} }

// Txt builds a leaf with text.
func Txt(name Name, text string) *Elem { return &Elem{Name: name, Text: text} }

// Href builds a D:href.
func Href(h string) *Elem { return Txt(D("href"), h) }

// With adds an attribute and returns the element.
func (e *Elem) With(name Name, value string) *Elem {
	e.Attrs = append(e.Attrs, Attr{Name: name, Value: value})
	return e
}

// Attr returns an attribute value by local name (any namespace).
func (e *Elem) Attr(local string) string {
	if e == nil {
		return ""
	}
	for _, a := range e.Attrs {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// Child returns the first child with the name, or nil.
func (e *Elem) Child(name Name) *Elem {
	if e == nil {
		return nil
	}
	for _, k := range e.Kids {
		if k.Name == name {
			return k
		}
	}
	return nil
}

// Children returns the children with the name.
func (e *Elem) Children(name Name) []*Elem {
	if e == nil {
		return nil
	}
	var out []*Elem
	for _, k := range e.Kids {
		if k.Name == name {
			out = append(out, k)
		}
	}
	return out
}

// Content returns the text of a leaf, trimmed.
func (e *Elem) Content() string {
	if e == nil {
		return ""
	}
	return strings.TrimSpace(e.Text)
}

// ErrSyntax is wrapped by every parse failure; handlers answer 400.
var ErrSyntax = errors.New("davxml: malformed XML")

// Parse reads one document. Namespace declarations are resolved and dropped.
func Parse(r io.Reader) (*Elem, error) {
	dec := xml.NewDecoder(r)
	dec.Strict = true
	var (
		stack []*Elem
		root  *Elem
		n     int
	)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrSyntax, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n++
			if len(stack) >= maxDepth || n > maxElements {
				return nil, fmt.Errorf("%w: too large", ErrSyntax)
			}
			e := &Elem{Name: t.Name}
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
					continue
				}
				e.Attrs = append(e.Attrs, Attr{Name: a.Name, Value: a.Value})
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.Kids = append(p.Kids, e)
			} else if root != nil {
				return nil, fmt.Errorf("%w: more than one root", ErrSyntax)
			} else {
				root = e
			}
			stack = append(stack, e)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].Text += string(t)
			}
		}
	}
	if root == nil {
		return nil, fmt.Errorf("%w: empty document", ErrSyntax)
	}
	return root, nil
}

// ParseBytes is Parse over a byte slice.
func ParseBytes(b []byte) (*Elem, error) { return Parse(bytes.NewReader(b)) }

// writer writes elements with prefixes.
type writer struct {
	b *bytes.Buffer
	n int
}

func (w *writer) prefixFor(ns string, scope map[string]string, decls *[][2]string) string {
	if ns == "" {
		return ""
	}
	if p, ok := scope[ns]; ok {
		return p
	}
	p, ok := knownPrefixes[ns]
	if !ok {
		p = fmt.Sprintf("x%d", w.n)
		w.n++
	}
	*decls = append(*decls, [2]string{p, ns})
	scope[ns] = p
	return p
}

// elem writes e. scope maps a namespace to the prefix in scope at the parent.
func (w *writer) elem(e *Elem, parent map[string]string) {
	scope := make(map[string]string, len(parent)+1)
	for k, v := range parent {
		scope[k] = v
	}
	var decls [][2]string
	qname := func(n Name) string {
		p := w.prefixFor(n.Space, scope, &decls)
		if p == "" {
			return n.Local
		}
		return p + ":" + n.Local
	}
	name := qname(e.Name)
	attrs := make([]string, 0, len(e.Attrs))
	for _, a := range e.Attrs {
		attrs = append(attrs, qname(a.Name)+`="`+escAttr(a.Value)+`"`)
	}
	w.b.WriteByte('<')
	w.b.WriteString(name)
	for _, d := range decls {
		fmt.Fprintf(w.b, ` xmlns:%s="%s"`, d[0], d[1])
	}
	for _, a := range attrs {
		w.b.WriteByte(' ')
		w.b.WriteString(a)
	}
	if len(e.Kids) == 0 && e.Text == "" {
		w.b.WriteString("/>")
		return
	}
	w.b.WriteByte('>')
	if len(e.Kids) > 0 {
		for _, k := range e.Kids {
			w.elem(k, scope)
		}
	} else {
		_ = xml.EscapeText(w.b, []byte(e.Text))
	}
	w.b.WriteString("</")
	w.b.WriteString(name)
	w.b.WriteByte('>')
}

func escAttr(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return strings.NewReplacer("\"", "&#34;", "\n", "&#xA;", "\r", "&#xD;", "\t", "&#x9;").Replace(b.String())
}

// Marshal writes the element on its own, declaring every namespace it uses. This is how dead properties are stored.
func Marshal(e *Elem) string {
	w := &writer{b: &bytes.Buffer{}}
	w.elem(e, map[string]string{})
	return w.b.String()
}

// Document writes an XML document. The root declares the five known namespaces, used or not.
func Document(e *Elem) []byte {
	scope := make(map[string]string, len(knownPrefixes))
	for ns, p := range knownPrefixes {
		scope[ns] = p
	}
	var buf bytes.Buffer
	(&writer{b: &buf}).elem(e, scope)
	s := buf.String()
	end := strings.IndexAny(s, " />")
	decl := ` xmlns:D="` + NSDAV + `" xmlns:C="` + NSCalDAV + `" xmlns:CR="` + NSCardDAV + `" xmlns:CS="` + NSCalServer + `" xmlns:A="` + NSApple + `"`
	var out bytes.Buffer
	out.WriteString(xml.Header)
	out.WriteString(s[:end] + decl + s[end:])
	return out.Bytes()
}

// Propstat is a group of properties with one status.
type Propstat struct {
	Status int
	Props  []*Elem
}

// Response is one D:response. Without propstats it carries Status for the href alone.
type Response struct {
	Href      string
	Status    int
	Propstats []Propstat
	Error     *Elem
}

// StatusLine is "HTTP/1.1 207 Multi-Status".
func StatusLine(code int) string {
	return fmt.Sprintf("HTTP/1.1 %d %s", code, http.StatusText(code))
}

func (r Response) elem() *Elem {
	e := El(D("response"), Href(r.Href))
	for _, ps := range r.Propstats {
		e.Kids = append(e.Kids, El(D("propstat"), El(D("prop"), ps.Props...), Txt(D("status"), StatusLine(ps.Status))))
	}
	if len(r.Propstats) == 0 && r.Status != 0 {
		e.Kids = append(e.Kids, Txt(D("status"), StatusLine(r.Status)))
	}
	if r.Error != nil {
		e.Kids = append(e.Kids, El(D("error"), r.Error))
	}
	return e
}

// Multistatus builds a D:multistatus document. syncToken is written when not empty.
func Multistatus(rs []Response, syncToken string) []byte {
	root := El(D("multistatus"))
	for _, r := range rs {
		root.Kids = append(root.Kids, r.elem())
	}
	if syncToken != "" {
		root.Kids = append(root.Kids, Txt(D("sync-token"), syncToken))
	}
	return Document(root)
}

// Error builds a D:error document holding the precondition element.
func Error(precondition *Elem) []byte {
	return Document(El(D("error"), precondition))
}
