// @file text.go
// @description Plain text in and out: PlainText shows a text/plain body (escaped, links
// clickable and cleaned, quoted lines folded), and nodeText turns the sanitized tree into the
// text the finder reads and the snippet shows.
// Used by: sanitize.go; mail (read.go) for text/plain parts.
package sanitize

import (
	"html"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"
)

var (
	urlRe     = regexp.MustCompile(`https?://[^\s<>"']+`)
	attribRe  = regexp.MustCompile(`(?i)^(on .{1,200} wrote:|op .{1,200} schreef .{1,200}:|am .{1,200} schrieb .{1,200}:|le .{1,200} a écrit\s*:)$`)
	trailPunc = ".,;:!?)]}"
)

// PlainText shows a text/plain body: HTML escaped, http(s) links clickable (tracking removed),
// runs of "> " lines folded into <details>. Text is the input with the quote markers kept.
func PlainText(text string) Result {
	var res Result
	var b strings.Builder
	b.WriteString(`<div style="white-space:pre-wrap;word-wrap:break-word">`)
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		if !isQuoted(lines[i]) && !(attribRe.MatchString(strings.TrimSpace(lines[i])) && i+1 < len(lines) && isQuoted(lines[i+1])) {
			b.WriteString(linkify(lines[i], &res.Trackers.Links))
			if i < len(lines)-1 {
				b.WriteString("\n")
			}
			continue
		}
		b.WriteString("<details><summary>…</summary>")
		for ; i < len(lines) && (isQuoted(lines[i]) || attribRe.MatchString(strings.TrimSpace(lines[i]))); i++ {
			b.WriteString(linkify(lines[i], &res.Trackers.Links))
			b.WriteString("\n")
		}
		i--
		b.WriteString("</details>")
		res.Quoted = true
	}
	b.WriteString("</div>")
	res.HTML = b.String()
	res.Text = text
	return res
}

func isQuoted(line string) bool { return strings.HasPrefix(strings.TrimLeft(line, " "), ">") }

// linkify escapes one line and turns http(s) URLs into links.
func linkify(line string, links *int) string {
	var b strings.Builder
	last := 0
	for _, loc := range urlRe.FindAllStringIndex(line, -1) {
		raw := line[loc[0]:loc[1]]
		trail := ""
		for raw != "" && strings.ContainsRune(trailPunc, rune(raw[len(raw)-1])) {
			trail = raw[len(raw)-1:] + trail
			raw = raw[:len(raw)-1]
		}
		cleaned, tracked := cleanLink(raw)
		if defangRe.MatchString(cleaned) {
			continue // "https://javascript:0" is a host and a port, but not a link worth the doubt
		}
		if tracked {
			*links++
		}
		b.WriteString(esc(line[last:loc[0]]))
		b.WriteString(`<a href="` + html.EscapeString(cleaned) + `" target="_blank" rel="noopener noreferrer">`)
		b.WriteString(esc(raw) + "</a>" + esc(trail))
		last = loc[1]
	}
	b.WriteString(esc(line[last:]))
	return b.String()
}

func esc(s string) string { return html.EscapeString(defang(s)) }

var blockTags = map[string]bool{
	"p": true, "div": true, "br": true, "tr": true, "li": true, "h1": true, "h2": true,
	"h3": true, "h4": true, "h5": true, "h6": true, "blockquote": true, "table": true,
	"ul": true, "ol": true, "hr": true, "pre": true, "section": true, "article": true,
	"header": true, "footer": true, "details": true, "summary": false, "dt": true, "dd": true,
}

// nodeText renders the visible text of a tree: block elements break lines, cells are
// separated by a space, whitespace runs collapse. style elements contribute nothing.
func nodeText(root *xhtml.Node) string {
	var b strings.Builder
	var rec func(n *xhtml.Node)
	rec = func(n *xhtml.Node) {
		switch n.Type {
		case xhtml.TextNode:
			b.WriteString(n.Data)
		case xhtml.ElementNode:
			if n.Data == "style" || n.Data == "summary" {
				return
			}
			if blockTags[n.Data] {
				b.WriteString("\n")
			} else if n.Data == "td" || n.Data == "th" {
				b.WriteString(" ")
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				rec(c)
			}
			if blockTags[n.Data] {
				b.WriteString("\n")
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			rec(c)
		}
	}
	rec(root)
	lines := strings.Split(b.String(), "\n")
	out := lines[:0]
	blank := true
	for _, l := range lines {
		l = strings.Join(strings.Fields(strings.ReplaceAll(l, "​", "")), " ")
		if l == "" {
			if !blank {
				out = append(out, "")
			}
			blank = true
			continue
		}
		out = append(out, l)
		blank = false
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
