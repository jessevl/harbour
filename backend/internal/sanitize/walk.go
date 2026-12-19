// @file walk.go
// @description The tree pass: removes what must not exist, unwraps what is merely unknown,
// rewrites every image URL (src, background, CSS url()) to a proxy URL, cleans links, filters
// styles and folds quoted text. It runs on the parsed tree, so entity tricks and tag
// obfuscation are already resolved when it looks at a value.
// Used by: sanitize.go.
package sanitize

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const maxDepth = 100 // deeper elements are unwrapped; keeps rendering and the reader bounded

var (
	defangRe = regexp.MustCompile(`(?i)(?:java|vb)script:|data:text`)
)

type walker struct {
	opt    Options
	images []Image
	imgIdx map[string]int
	// proxied[n] is what ImageURL answered for image n, so a repeated URL asks once.
	proxied []string
	pixels  int
	links   int
	quoted  bool
}

// defang breaks the literal "javascript:", "vbscript:" and "data:text" in text and in
// attribute values that are not URLs, so the output never contains them as strings.
func defang(s string) string {
	if !strings.Contains(s, ":") {
		return s
	}
	return defangRe.ReplaceAllStringFunc(s, func(m string) string {
		return m[:1] + "​" + m[1:]
	})
}

// cleanRaw removes the whitespace, control and format characters browsers ignore inside URLs
// ("jav&#x09;ascript:").
func cleanRaw(s string) string {
	return strings.Map(func(r rune) rune {
		if r <= 0x20 || r == 0x7f || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}

// walk processes the children of parent in place.
func (w *walker) walk(parent *html.Node, depth int, inQuote bool) {
	for c := parent.FirstChild; c != nil; {
		next := c.NextSibling
		switch c.Type {
		case html.TextNode:
			c.Data = defang(c.Data)
		case html.ElementNode:
			next = w.element(parent, c, depth, inQuote)
		case html.DocumentNode:
			w.walk(c, depth, inQuote)
		default: // comments, doctype, processing instructions
			parent.RemoveChild(c)
		}
		c = next
	}
}

// unwrap replaces n by its children and returns the first of them for reprocessing (nil
// when n was empty).
func unwrap(parent, n *html.Node) *html.Node {
	first := n.FirstChild
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		n.RemoveChild(c)
		parent.InsertBefore(c, n)
		c = next
	}
	parent.RemoveChild(n)
	return first
}

// orNext picks where to continue after an unwrap: the first moved child, or the sibling that
// followed when the element was empty.
func orNext(moved, next *html.Node) *html.Node {
	if moved != nil {
		return moved
	}
	return next
}

// element handles one element and returns the next sibling to visit.
func (w *walker) element(parent, n *html.Node, depth int, inQuote bool) *html.Node {
	next := n.NextSibling
	tag := n.Data
	if n.Namespace != "" || dropElements[tag] {
		parent.RemoveChild(n)
		return next
	}
	switch tag {
	case "html", "head", "form", "label", "fieldset", "legend", "button", "picture", "map":
		return orNext(unwrap(parent, n), next)
	case "body":
		n.Data, n.DataAtom, tag = "div", atom.Div, "div"
	case "style":
		w.style(parent, n)
		return next
	}
	if !allowedSet[tag] || depth >= maxDepth {
		return orNext(unwrap(parent, n), next)
	}

	fold := !inQuote && isQuote(n) // before attrs drops the type attribute
	switch tag {
	case "img":
		if !w.image(n) {
			parent.RemoveChild(n)
		}
		return next
	case "a":
		if !w.link(n) {
			return orNext(unwrap(parent, n), next)
		}
	default:
		w.attrs(n)
	}

	w.walk(n, depth+1, inQuote || fold)
	if fold {
		wrapQuote(parent, n)
		w.quoted = true
	}
	return next
}

var allowedSet = func() map[string]bool {
	m := map[string]bool{}
	for _, t := range allowedElements {
		m[t] = true
	}
	return m
}()

// attrs filters n's attributes through the tables in policy.go and rewrites the style.
func (w *walker) attrs(n *html.Node) {
	kept := n.Attr[:0:0]
	for _, a := range n.Attr {
		if a.Namespace != "" {
			continue
		}
		key := strings.ToLower(a.Key)
		val := a.Val
		switch key {
		case "style":
			val = sanitizeDecls(val, w.cssURL)
			if val == "" {
				continue
			}
		case "background":
			u, ok, tracker := w.imageSrc(cleanRaw(val))
			if tracker {
				w.pixels++
			}
			if !ok {
				continue
			}
			val = u
		case "href", "src", "target", "rel":
			continue // only a and img set these, in their own handlers
		default:
			val = defang(val)
		}
		if attrAllowed(n.Data, key, val) {
			kept = append(kept, html.Attribute{Key: key, Val: val})
		}
	}
	n.Attr = kept
}

// link validates href, unwraps trackers and sets the target and rel the reader requires.
func (w *walker) link(n *html.Node) bool {
	href := ""
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, "href") {
			href = cleanRaw(a.Val)
		}
	}
	u, err := url.Parse(href)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if u.Host == "" {
			return false
		}
		cleaned, tracked := cleanLink(href)
		if defangRe.MatchString(cleaned) {
			return false
		}
		if tracked {
			w.links++
		}
		href = cleaned
	case "mailto", "tel":
	default:
		return false
	}
	w.attrs(n)
	n.Attr = append(n.Attr,
		html.Attribute{Key: "href", Val: href},
		html.Attribute{Key: "target", Val: "_blank"},
		html.Attribute{Key: "rel", Val: "noopener noreferrer"},
	)
	return true
}

// style reduces a <style> element to its safe rules, or removes it.
func (w *walker) style(parent, n *html.Node) {
	var sb strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			sb.WriteString(c.Data)
		}
	}
	css := sanitizeSheet(sb.String(), w.cssURL, 0)
	if css == "" {
		parent.RemoveChild(n)
		return
	}
	for c := n.FirstChild; c != nil; c = n.FirstChild {
		n.RemoveChild(c)
	}
	n.Attr = nil
	n.AppendChild(&html.Node{Type: html.TextNode, Data: css})
}

// isQuote recognises the quote blocks mail clients write.
func isQuote(n *html.Node) bool {
	if n.Data != "blockquote" && n.Data != "div" {
		return false
	}
	for _, a := range n.Attr {
		switch a.Key {
		case "type":
			if n.Data == "blockquote" && strings.EqualFold(a.Val, "cite") {
				return true
			}
		case "class":
			for _, c := range strings.Fields(a.Val) {
				if c == "gmail_quote" || c == "yahoo_quoted" || c == "moz-cite-prefix" {
					return true
				}
			}
		}
	}
	return false
}

// wrapQuote folds n into <details><summary>…</summary>n</details>.
func wrapQuote(parent, n *html.Node) {
	d := &html.Node{Type: html.ElementNode, Data: "details", DataAtom: atom.Details}
	s := &html.Node{Type: html.ElementNode, Data: "summary", DataAtom: atom.Summary}
	s.AppendChild(&html.Node{Type: html.TextNode, Data: "…"})
	parent.InsertBefore(d, n)
	parent.RemoveChild(n)
	d.AppendChild(s)
	d.AppendChild(n)
}
