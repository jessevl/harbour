// @file compose.go
// @description The compose set: what a mail Harbour writes may hold. Compose reads any HTML (the editor's,
// a paste, the original of a reply) into a small model of paragraphs, one heading (h1 to h6 all read as it), bulleted
// and numbered lists nested up to four levels, and quotes, with bold, italic, underline (u, ins), strikethrough (s,
// strike, del), links and line breaks inside them, and pictures that travel inside the mail (cid:), and renders that model as canonical HTML and as plain text
// (compose_render.go). Everything else is dropped (a picture with any other src, remote or data, with it): unknown elements are unwrapped to their text, active and hidden
// ones go with their content, and a link survives only with an http, https, mailto or tel address.
// Used by: mail (drafts.go cleans every saved body, draft_new.go quotes the original of a reply or forward). The
// TypeScript twin is frontend/src/lib/richText.ts; both pass shared/compose-vectors.json.
package sanitize

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Rich is a body in the compose set: canonical HTML and the plain text read from it.
type Rich struct {
	HTML string
	Text string
}

// Compose reduces HTML to the compose set.
func Compose(src string) Rich {
	if len(src) > MaxHTML {
		src = strings.ToValidUTF8(src[:MaxHTML], "")
	}
	root, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return ComposeText(src)
	}
	b := &rbuilder{}
	b.children(root, rmarks{}, 0)
	b.flush("p")
	return renderRich(b.blocks)
}

// span is a run of text with the same marks; "\n" in text is a line break.
type span struct {
	text                            string
	bold, italic, underline, strike bool
	href                            string
	color, bg                       string // "#rrggbb" or ""
	size                            string // "small", "large" or "" for the normal size
}

// item is a list item: its line, and the lists nested under it.
type item struct {
	spans []span
	lists []rblock
}

// rblock is a paragraph or the heading (spans), a list (items), a quote (children) or a picture (cid, alt, size).
type rblock struct {
	kind     string // "p", "h", "ul", "ol", "quote", "img", "hr"
	spans    []span
	align    string // a paragraph or the heading: "center", "right" or "" for the start of the line
	items    []item
	children []rblock
	cid, alt string // a picture: the Content-ID of its part (without "cid:") and its name
	size     string // a picture: "small", "medium", "full" or "natural"
}

type rmarks struct {
	bold, italic, underline, strike, pre bool
	href                                 string
	color, bg, size                      string
}

func (m rmarks) span(text string) span {
	return span{text: text, bold: m.bold, italic: m.italic, underline: m.underline, strike: m.strike, href: m.href, color: m.color, bg: m.bg, size: m.size}
}

const (
	composeMaxDepth = 200
	// composeMaxLevels is how many levels a list may nest (the first counts); deeper ones are flattened into the last.
	composeMaxLevels = 4
)

// composeDrop are removed with their content: the reading policy's dropped elements, and what never belongs in a
// written mail's text (styles, the head, buttons, images).
var composeDrop = func() map[string]bool {
	m := map[string]bool{"style": true, "head": true, "button": true, "picture": true}
	for k := range dropElements {
		m[k] = true
	}
	return m
}()

// composeBlocks end the paragraph before and after them.
var composeBlocks = map[string]bool{
	"p": true, "div": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"li": true, "dl": true, "dt": true, "dd": true, "table": true, "thead": true, "tbody": true, "tfoot": true,
	"tr": true, "caption": true, "pre": true, "hr": true, "section": true, "article": true, "header": true,
	"footer": true, "main": true, "nav": true, "aside": true, "address": true, "center": true, "figure": true,
	"figcaption": true, "details": true, "summary": true, "fieldset": true, "legend": true, "form": true,
}

var composeHeadings = map[string]bool{"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true}

var composeHiddenRe = regexp.MustCompile(`(?i)display\s*:\s*none`)

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

// composeHref is the address a link keeps, or "" when it is not one a written mail may carry.
func composeHref(raw string) string {
	href := cleanRaw(raw)
	u, err := url.Parse(href)
	if err != nil || defangRe.MatchString(href) {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if u.Host == "" {
			return ""
		}
		return href
	case "mailto", "tel":
		if u.Opaque == "" && u.Path == "" {
			return ""
		}
		return href
	}
	return ""
}

type rbuilder struct {
	blocks []rblock
	run    []span
	level  int    // how deep in lists this builder reads: a list read here is level + 1
	align  string // the alignment of the block being read, which the paragraphs made from it take
}

// flush ends the paragraph (or heading) being collected; one with nothing but white space is not kept.
func (b *rbuilder) flush(kind string) {
	spans := trimSpans(b.run)
	b.run = nil
	if len(spans) > 0 {
		b.blocks = append(b.blocks, rblock{kind: kind, spans: spans, align: b.align})
	}
}

func (b *rbuilder) children(n *html.Node, m rmarks, depth int) {
	if depth > composeMaxDepth {
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.node(c, m, depth+1)
	}
}

var spaceRe = regexp.MustCompile(`[ \t\n\r\f]+`)

func (b *rbuilder) text(s string, m rmarks) {
	s = strings.ReplaceAll(s, "\ufeff", "") // the zero-width marks an editor leaves in empty lines
	if m.pre {
		s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
		s = strings.Map(func(r rune) rune {
			if r == '\t' || r == '\f' {
				return ' '
			}
			return r
		}, s)
	} else {
		s = spaceRe.ReplaceAllString(s, " ")
	}
	if s == "" {
		return
	}
	b.run = append(b.run, m.span(s))
}

func (b *rbuilder) node(n *html.Node, m rmarks, depth int) {
	switch n.Type {
	case html.TextNode:
		b.text(n.Data, m)
		return
	case html.DocumentNode:
		b.children(n, m, depth)
		return
	case html.ElementNode:
	default:
		return
	}
	tag := strings.ToLower(n.Data)
	if composeDrop[tag] || composeHiddenRe.MatchString(attr(n, "style")) || hasAttr(n, "hidden") {
		return
	}
	m = m.styled(n, tag)
	switch tag {
	case "br":
		b.run = append(b.run, m.span("\n"))
	case "hr":
		b.flush("p")
		b.blocks = append(b.blocks, rblock{kind: "hr"})
	case "img":
		// Only a picture that travels inside the mail (cid:) is kept; a remote one is never written into a mail.
		if cid := composeCID(attr(n, "src")); cid != "" {
			b.flush("p")
			b.blocks = append(b.blocks, rblock{kind: "img", cid: cid, alt: composeAlt(attr(n, "alt")), size: pictureSize(n)})
		}
	case "b", "strong":
		m.bold = true
		b.children(n, m, depth)
	case "i", "em":
		m.italic = true
		b.children(n, m, depth)
	case "u", "ins":
		m.underline = true
		b.children(n, m, depth)
	case "s", "strike", "del":
		m.strike = true
		b.children(n, m, depth)
	case "a":
		if h := composeHref(attr(n, "href")); h != "" {
			m.href = h
		}
		b.children(n, m, depth)
	case "td", "th":
		b.run = append(b.run, span{text: " "})
		b.children(n, m, depth)
		b.run = append(b.run, span{text: " "})
	case "blockquote":
		b.flush("p")
		inner := &rbuilder{level: b.level}
		inner.children(n, rmarks{}, depth)
		inner.flush("p")
		if len(inner.blocks) > 0 {
			b.blocks = append(b.blocks, rblock{kind: "quote", children: inner.blocks})
		}
	case "ul", "ol":
		b.flush("p")
		if items := listItems(n, depth, b.level+1); len(items) > 0 {
			kind := "ul"
			if tag == "ol" {
				kind = "ol"
			}
			b.blocks = append(b.blocks, rblock{kind: kind, items: items})
		}
	default:
		if !composeBlocks[tag] {
			b.children(n, m, depth)
			return
		}
		b.flush("p")
		before := len(b.blocks)
		// A block starts its marks again, but its colours and size are inherited, and so is the alignment of the block around it.
		inner := rmarks{pre: m.pre || tag == "pre", color: m.color, bg: m.bg, size: m.size}
		outer := b.align
		if a, ok := alignOf(n, tag); ok {
			b.align = a
		}
		b.children(n, inner, depth)
		kind := "p"
		if composeHeadings[tag] {
			kind = "h"
		}
		b.flush(kind)
		if len(b.blocks) == before && (tag == "p" || tag == "div" || kind == "h") {
			b.blocks = append(b.blocks, rblock{kind: kind, align: b.align}) // an explicit empty line: <p><br></p>, <h3><br></h3>
		}
		b.align = outer
	}
}

var cidRe = regexp.MustCompile(`^[A-Za-z0-9._@~+=-]{1,128}$`)

// composeCID is the Content-ID a src of "cid:..." names, "" for any other src.
func composeCID(src string) string {
	src = strings.TrimSpace(src)
	if len(src) < 5 || !strings.EqualFold(src[:4], "cid:") {
		return ""
	}
	id := strings.Trim(strings.TrimSpace(src[4:]), "<>")
	if !cidRe.MatchString(id) {
		return ""
	}
	return id
}

// composeAlt is the name of a picture: one line without control characters, at most 120 characters.
func composeAlt(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 120 {
		s = string(r[:120])
	}
	return s
}

var autoRe = regexp.MustCompile(`(?i)(?:^|[;\s])width\s*:\s*auto\b`)

var widthRe = regexp.MustCompile(`(?i)(?:^|[;\s])width\s*:\s*(\d+(?:\.\d+)?)\s*(px|%)?`)

// pictureSize reads a picture's width: no width or one over 560 px is full, up to 280 small, the rest medium.
func pictureSize(n *html.Node) string {
	if autoRe.MatchString(attr(n, "style")) {
		return "natural"
	}
	w := -1.0
	if v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(attr(n, "width"), "px")), 64); err == nil {
		w = v
	}
	if m := widthRe.FindStringSubmatch(attr(n, "style")); m != nil && m[2] != "%" {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			w = v
		}
	}
	switch {
	case w <= 0 || w > 560:
		return "full"
	case w <= 280:
		return "small"
	}
	return "medium"
}

func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return true
		}
	}
	return false
}

// listItems reads the list at level (the first list is 1): each li is an item (its paragraphs joined by line
// breaks), a list inside an item is nested under it, and an empty li is an empty item. Lists below the fourth level
// are flattened into it as items of the same list.
func listItems(n *html.Node, depth, level int) []item {
	var items []item
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode && strings.TrimSpace(c.Data) == "" {
			continue
		}
		sub := &rbuilder{level: level}
		isItem := c.Type == html.ElementNode && strings.EqualFold(c.Data, "li")
		if isItem {
			sub.children(c, rmarks{}, depth+1)
		} else {
			sub.node(c, rmarks{}, depth+1)
		}
		sub.flush("p")
		if len(sub.blocks) == 0 {
			if isItem {
				items = append(items, item{})
			}
			continue
		}
		var cur *item
		push := func() {
			if cur != nil {
				items = append(items, *cur)
			}
			cur = nil
		}
		var add func(blocks []rblock)
		add = func(blocks []rblock) {
			for _, blk := range blocks {
				switch blk.kind {
				case "p", "h":
					if cur != nil && len(cur.lists) > 0 {
						push()
					}
					if cur != nil {
						cur.spans = append(cur.spans, span{text: "\n"})
						cur.spans = append(cur.spans, blk.spans...)
					} else {
						cur = &item{spans: append([]span(nil), blk.spans...)}
					}
				case "ul", "ol":
					switch {
					case level >= composeMaxLevels:
						push()
						items = append(items, blk.items...)
					case cur != nil:
						cur.lists = append(cur.lists, blk)
					case !isItem && len(items) > 0:
						items[len(items)-1].lists = append(items[len(items)-1].lists, blk)
					default:
						cur = &item{lists: []rblock{blk}}
					}
				case "quote":
					add(blk.children)
				}
			}
		}
		add(sub.blocks)
		push()
	}
	return items
}

// trimSpans collapses white space as a browser shows it: no space at the start or end of a line or after another
// space, one trailing line break dropped (a <br> at the end of a paragraph draws nothing), empty spans removed and
// neighbours with the same marks merged.
func trimSpans(in []span) []span {
	var out []span
	lastSpace := true
	for _, s := range in {
		var t strings.Builder
		for _, r := range s.text {
			switch {
			case r == ' ' && lastSpace:
				continue
			case r == '\n':
				trimTrailingSpace(&out, &t)
				t.WriteRune(r)
				lastSpace = true
			default:
				t.WriteRune(r)
				lastSpace = r == ' '
			}
		}
		if t.Len() > 0 {
			s.text = t.String()
			out = appendSpan(out, s)
		}
	}
	trimTrailingSpace(&out, nil)
	if n := len(out); n > 0 && strings.HasSuffix(out[n-1].text, "\n") {
		out[n-1].text = strings.TrimSuffix(out[n-1].text, "\n")
		if out[n-1].text == "" {
			out = out[:n-1]
		}
	}
	return out
}

// trimTrailingSpace removes one space before a line break or the end: in the builder being filled, else in the last
// span already out.
func trimTrailingSpace(out *[]span, t *strings.Builder) {
	if t != nil && t.Len() > 0 {
		if s := t.String(); strings.HasSuffix(s, " ") {
			t.Reset()
			t.WriteString(strings.TrimSuffix(s, " "))
		}
		return
	}
	if n := len(*out); n > 0 && strings.HasSuffix((*out)[n-1].text, " ") {
		(*out)[n-1].text = strings.TrimSuffix((*out)[n-1].text, " ")
		if (*out)[n-1].text == "" {
			*out = (*out)[:n-1]
		}
	}
}

func appendSpan(out []span, s span) []span {
	if n := len(out); n > 0 && out[n-1].bold == s.bold && out[n-1].italic == s.italic && out[n-1].underline == s.underline && out[n-1].strike == s.strike && out[n-1].href == s.href && out[n-1].color == s.color && out[n-1].bg == s.bg && out[n-1].size == s.size {
		out[n-1].text += s.text
		return out
	}
	return append(out, s)
}
