// @file compose_render.go
// @description The compose model out and plain text in: renderRich writes the canonical HTML of compose.go's model
// (p, h3, ul, ol, li, blockquote, strong, em, u, s, a href, br, img of a cid: picture, hr and span with a colour, highlight or size, and a text-align on p and h3, nothing else; lists nest inside li) and the plain
// text that goes beside it in a sent mail (a heading as its line, lists as "- " and "1. " with nested items indented
// two spaces a level, underline and strikethrough dropped, a link as its text followed by its address, quotes with
// "> "); ComposeText reads
// plain text into the same model (a line per paragraph, "> " runs as quotes, "- " and "1. " runs as lists, bare
// addresses as links). A bluemonday policy of exactly the compose set re-checks the HTML.
// Used by: compose.go; mail through Compose and ComposeText.
package sanitize

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/microcosm-cc/bluemonday"
)

var composePolicy = sync.OnceValue(func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("p", "h3", "br", "strong", "em", "u", "s", "ul", "ol", "li", "blockquote", "img", "hr", "span")
	p.AllowAttrs("src").Matching(regexp.MustCompile(`^cid:[A-Za-z0-9._@~+=-]{1,128}$`)).OnElements("img")
	p.AllowAttrs("alt").Matching(regexp.MustCompile(`^[^\x00-\x1f]*$`)).OnElements("img")
	p.AllowAttrs("style").Matching(regexp.MustCompile(`^text-align:(center|right)$`)).OnElements("p", "h3")
	p.AllowAttrs("style").Matching(regexp.MustCompile(`^(color:#[0-9a-f]{6}|background-color:#[0-9a-f]{6}|font-size:(small|large))(;(color:#[0-9a-f]{6}|background-color:#[0-9a-f]{6}|font-size:(small|large)))*$`)).OnElements("span")
	p.AllowAttrs("width").Matching(regexp.MustCompile(`^(200|400)$`)).OnElements("img")
	p.AllowAttrs("style").Matching(regexp.MustCompile(`^(width:(100%|auto);)?max-width:100%;height:auto$`)).OnElements("img")
	p.AllowAttrs("href").OnElements("a")
	p.AllowURLSchemes("http", "https", "mailto", "tel", "cid") // cid only ever appears as the src of a picture (renderRich writes no other)
	p.RequireParseableURLs(true)
	return p
})

// renderRich writes the model as canonical HTML and as text.
func renderRich(blocks []rblock) Rich {
	var b strings.Builder
	writeBlocks(&b, blocks)
	out := b.String()
	if checked := composePolicy().Sanitize(out); checked != out {
		// The renderer and the policy disagree, which a test would have caught: send the text, never unchecked HTML.
		text := richText(blocks)
		return Rich{HTML: textOnlyHTML(text), Text: text}
	}
	return Rich{HTML: out, Text: richText(blocks)}
}

func textOnlyHTML(text string) string {
	var b strings.Builder
	for _, line := range strings.Split(text, "\n") {
		b.WriteString("<p>")
		writeInline(&b, []span{{text: line}})
		b.WriteString("</p>")
	}
	return b.String()
}

func writeBlocks(b *strings.Builder, blocks []rblock) {
	for _, blk := range blocks {
		switch blk.kind {
		case "p":
			b.WriteString("<p" + alignAttr(blk.align) + ">")
			writeInline(b, blk.spans)
			b.WriteString("</p>")
		case "h":
			b.WriteString("<h3" + alignAttr(blk.align) + ">")
			writeInline(b, blk.spans)
			b.WriteString("</h3>")
		case "hr":
			b.WriteString("<hr>")
		case "ul", "ol":
			writeList(b, blk)
		case "img":
			writePicture(b, blk)
		case "quote":
			b.WriteString("<blockquote>")
			writeBlocks(b, blk.children)
			b.WriteString("</blockquote>")
		}
	}
}

// alignAttr is the style attribute of an aligned paragraph, nothing for the start of the line.
func alignAttr(align string) string {
	if align == "" {
		return ""
	}
	return ` style="text-align:` + align + `"`
}

// spanStyle is the style attribute of a coloured, highlighted or sized run of text, "" when it has none.
func spanStyle(s span) string {
	var parts []string
	if s.color != "" {
		parts = append(parts, "color:"+s.color)
	}
	if s.bg != "" {
		parts = append(parts, "background-color:"+s.bg)
	}
	if s.size != "" {
		parts = append(parts, "font-size:"+s.size)
	}
	if len(parts) == 0 {
		return ""
	}
	return ` style="` + strings.Join(parts, ";") + `"`
}

// writePicture writes a picture as a paragraph of its own: small and medium are 200 and 400 px wide, full is the width
// of the mail, natural is the picture's own size (never stretched), and none is ever wider than the window it is read in.
func writePicture(b *strings.Builder, blk rblock) {
	b.WriteString(`<p><img src="cid:` + blk.cid + `" alt="` + html.EscapeString(blk.alt) + `"`)
	style := `max-width:100%;height:auto`
	switch blk.size {
	case "small":
		b.WriteString(` width="200"`)
	case "medium":
		b.WriteString(` width="400"`)
	case "natural":
		style = `width:auto;` + style
	default:
		style = `width:100%;` + style
	}
	b.WriteString(` style="` + style + `"></p>`)
}

// writeList writes a list; an item with nothing but lists under it writes no text of its own.
func writeList(b *strings.Builder, l rblock) {
	b.WriteString("<" + l.kind + ">")
	for _, it := range l.items {
		b.WriteString("<li>")
		if len(it.spans) > 0 || len(it.lists) == 0 {
			writeInline(b, it.spans)
		}
		for _, sub := range it.lists {
			writeList(b, sub)
		}
		b.WriteString("</li>")
	}
	b.WriteString("</" + l.kind + ">")
}

// writeInline writes the spans of a line; an empty one is <br>, and a trailing line break gets a second <br> so it
// shows (and reads back) as an empty last line.
func writeInline(b *strings.Builder, spans []span) {
	text := ""
	for i := 0; i < len(spans); {
		href := spans[i].href
		j := i
		for j < len(spans) && spans[j].href == href {
			j++
		}
		if href != "" {
			b.WriteString(`<a href="` + html.EscapeString(href) + `">`)
		}
		for _, s := range spans[i:j] {
			// strong > em > u > s, the order the client writes too.
			for _, t := range []struct {
				on  bool
				tag string
			}{{s.bold, "strong"}, {s.italic, "em"}, {s.underline, "u"}, {s.strike, "s"}} {
				if t.on {
					b.WriteString("<" + t.tag + ">")
				}
			}
			st := spanStyle(s)
			if st != "" {
				b.WriteString("<span" + st + ">")
			}
			b.WriteString(strings.ReplaceAll(html.EscapeString(s.text), "\n", "<br>"))
			if st != "" {
				b.WriteString("</span>")
			}
			for _, t := range []struct {
				on  bool
				tag string
			}{{s.strike, "s"}, {s.underline, "u"}, {s.italic, "em"}, {s.bold, "strong"}} {
				if t.on {
					b.WriteString("</" + t.tag + ">")
				}
			}
			text += s.text
		}
		if href != "" {
			b.WriteString("</a>")
		}
		i = j
	}
	if text == "" || strings.HasSuffix(text, "\n") {
		b.WriteString("<br>")
	}
}

// richText is the model as plain text: a line per paragraph, no space at the end of a line, nothing after the last
// word. A line of just "--" is the signature separator, which plain text writes "-- " (RFC 3676); HTML cannot keep
// that trailing space.
func richText(blocks []rblock) string {
	lines := textLines(blocks)
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
		if lines[i] == "--" {
			lines[i] = "-- "
		}
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func textLines(blocks []rblock) []string {
	var lines []string
	for _, blk := range blocks {
		switch blk.kind {
		case "p", "h":
			lines = append(lines, strings.Split(inlineText(blk.spans), "\n")...)
		case "ul", "ol":
			lines = listLines(lines, blk, "")
		case "img":
			lines = append(lines, pictureLine(blk.alt))
		case "hr":
			lines = append(lines, "---")
		case "quote":
			for _, l := range textLines(blk.children) {
				if strings.TrimRight(l, " ") == "" {
					lines = append(lines, ">")
				} else {
					lines = append(lines, "> "+l)
				}
			}
		}
	}
	return lines
}

// pictureLine is what the plain text says where a picture is.
func pictureLine(name string) string {
	if name == "" {
		return "[picture]"
	}
	return "[picture: " + name + "]"
}

// listLines adds a list's lines: nested items are indented two spaces a level, and numbering starts again in each list.
func listLines(lines []string, l rblock, indent string) []string {
	for i, it := range l.items {
		prefix := "- "
		if l.kind == "ol" {
			prefix = strconv.Itoa(i+1) + ". "
		}
		for k, line := range strings.Split(inlineText(it.spans), "\n") {
			if k == 0 {
				lines = append(lines, indent+prefix+line)
			} else {
				lines = append(lines, indent+strings.Repeat(" ", len(prefix))+line)
			}
		}
		for _, sub := range it.lists {
			lines = listLines(lines, sub, indent+"  ")
		}
	}
	return lines
}

// inlineText is a line's text; a link is its words followed by its address in angle brackets, or the address alone
// when the words are the address.
func inlineText(spans []span) string {
	var b strings.Builder
	for i := 0; i < len(spans); {
		href := spans[i].href
		j := i
		var words strings.Builder
		for j < len(spans) && spans[j].href == href {
			words.WriteString(spans[j].text)
			j++
		}
		w := words.String()
		if href == "" {
			b.WriteString(w)
		} else {
			shown := strings.TrimPrefix(strings.TrimPrefix(href, "mailto:"), "tel:")
			if strings.TrimSpace(w) == "" || w == href || w == shown {
				b.WriteString(shown)
			} else {
				b.WriteString(w + " <" + shown + ">")
			}
		}
		i = j
	}
	return b.String()
}

var (
	bulletRe   = regexp.MustCompile(`^[-*•] (.*)$`)
	numberedRe = regexp.MustCompile(`^\d{1,3}[.)] (.*)$`)
	tabsRe     = regexp.MustCompile("[ \t]+")
	bareURLRe  = regexp.MustCompile(`https?://[^\s<>"]+`)
)

// ComposeText reads plain text into the compose set.
func ComposeText(text string) Rich {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	return renderRich(textBlocks(strings.Split(text, "\n")))
}

func isQuoteLine(l string) bool { return strings.HasPrefix(l, ">") }

func textBlocks(lines []string) []rblock {
	var out []rblock
	for i := 0; i < len(lines); {
		l := lines[i]
		switch {
		case isQuoteLine(l):
			var inner []string
			for ; i < len(lines) && isQuoteLine(lines[i]); i++ {
				q := strings.TrimPrefix(lines[i], ">")
				inner = append(inner, strings.TrimPrefix(q, " "))
			}
			out = append(out, rblock{kind: "quote", children: textBlocks(inner)})
		case bulletRe.MatchString(l), numberedRe.MatchString(l):
			re, kind := bulletRe, "ul"
			if !bulletRe.MatchString(l) {
				re, kind = numberedRe, "ol"
			}
			blk := rblock{kind: kind}
			for ; i < len(lines) && re.MatchString(lines[i]); i++ {
				blk.items = append(blk.items, item{spans: linkified(re.FindStringSubmatch(lines[i])[1])})
			}
			out = append(out, blk)
		default:
			out = append(out, rblock{kind: "p", spans: linkified(l)})
			i++
		}
	}
	return out
}

// linkified is one line of text with its bare http(s) addresses as links, trailing punctuation left outside.
func linkified(line string) []span {
	line = strings.TrimSpace(tabsRe.ReplaceAllString(line, " "))
	var out []span
	last := 0
	for _, loc := range bareURLRe.FindAllStringIndex(line, -1) {
		raw := line[loc[0]:loc[1]]
		for raw != "" && strings.ContainsRune(trailPunc+"'", rune(raw[len(raw)-1])) {
			raw = raw[:len(raw)-1]
		}
		href := composeHref(raw)
		if href == "" || href != raw {
			continue
		}
		if loc[0] > last {
			out = append(out, span{text: line[last:loc[0]]})
		}
		out = append(out, span{text: raw, href: raw})
		last = loc[0] + len(raw)
	}
	if last < len(line) {
		out = append(out, span{text: line[last:]})
	}
	return out
}
