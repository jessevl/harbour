// @file compose_style.go
// @description The styles the compose set keeps and how they are read: a text colour and a highlight (a hex colour; rgb() is read as one), one of two sizes besides the normal (small, large) and the alignment of a paragraph or the heading (centre, right), from `style` (color, background-color, background, font-size, text-align), from `font` (color, size) and from `align` and `center`. Everything else in a style is dropped. A colour a mail client draws by itself anyway (near black or near white text, a near white highlight) is not kept, so a quoted original does not carry its own default colours into the reply. The TypeScript twin is frontend/src/lib/richStyle.ts; both pass shared/compose-vectors.json.
// Used by: compose.go (reading), compose_render.go (writing the same shapes back).
package sanitize

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

var (
	hexColorRe = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)
	rgbColorRe = regexp.MustCompile(`(?i)^rgba?\(\s*(\d{1,3})\s*[, ]\s*(\d{1,3})\s*[, ]\s*(\d{1,3})\s*(?:[,/]\s*([\d.]+%?)\s*)?\)$`)
	lengthRe   = regexp.MustCompile(`(?i)^(\d+(?:\.\d+)?)\s*(px|pt|em|rem|%)?$`)
)

var namedColors = map[string]string{"red": "#ff0000", "blue": "#0000ff", "green": "#008000", "orange": "#ffa500", "purple": "#800080", "yellow": "#ffff00", "gray": "#808080", "grey": "#808080", "pink": "#ffc0cb", "teal": "#008080"}

// composeColor is a colour as "#rrggbb" in lower case, or "" when it is not one the set reads, is transparent, or is
// one a mail draws by itself (near black or near white text; near white as a highlight).
func composeColor(raw string, highlight bool) string {
	v := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "!important")))
	var r, g, b int
	switch {
	case hexColorRe.MatchString(v):
		h := v[1:]
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		n, _ := strconv.ParseUint(h, 16, 32)
		r, g, b = int(n>>16), int(n>>8&0xff), int(n&0xff)
	case rgbColorRe.MatchString(v):
		m := rgbColorRe.FindStringSubmatch(v)
		r, _ = strconv.Atoi(m[1])
		g, _ = strconv.Atoi(m[2])
		b, _ = strconv.Atoi(m[3])
		if r > 255 || g > 255 || b > 255 {
			return ""
		}
		if m[4] != "" {
			if a, err := strconv.ParseFloat(strings.TrimSuffix(m[4], "%"), 64); err != nil || a == 0 {
				return ""
			}
		}
	case namedColors[v] != "":
		return composeColor(namedColors[v], highlight)
	default:
		return ""
	}
	hi, lo := max(r, g, b), min(r, g, b)
	if hi-lo <= 12 {
		if highlight && hi >= 0xf0 {
			return ""
		}
		if !highlight && (hi <= 0x45 || hi >= 0xe8) {
			return ""
		}
	}
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

// composeSize reads a font-size: small or large, "" for the normal size; ok is false for a value that says nothing.
func composeSize(raw string) (size string, ok bool) {
	v := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "!important")))
	switch v {
	case "xx-small", "x-small", "small", "smaller":
		return "small", true
	case "medium", "initial", "inherit", "unset":
		return "", true
	case "large", "x-large", "xx-large", "xxx-large", "larger":
		return "large", true
	}
	m := lengthRe.FindStringSubmatch(v)
	if m == nil {
		return "", false
	}
	n, _ := strconv.ParseFloat(m[1], 64)
	switch m[2] {
	case "pt":
		n = n * 4 / 3
	case "em", "rem":
		n *= 16
	case "%":
		n = n * 16 / 100
	}
	switch {
	case n <= 12.5:
		return "small", true
	case n >= 17.5:
		return "large", true
	}
	return "", true
}

// styleDecls are a style attribute's declarations by lower-case property.
func styleDecls(style string) map[string]string {
	out := map[string]string{}
	for _, d := range strings.Split(style, ";") {
		k, v, ok := strings.Cut(d, ":")
		if !ok {
			continue
		}
		out[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
	}
	return out
}

// styled is the marks with what the element's own style, font attributes and (for font) size say put on them.
func (m rmarks) styled(n *html.Node, tag string) rmarks {
	if style := attr(n, "style"); style != "" {
		d := styleDecls(style)
		if v, ok := d["color"]; ok {
			m.color = composeColor(v, false)
		}
		for _, k := range []string{"background", "background-color"} {
			if v, ok := d[k]; ok {
				m.bg = composeColor(v, true)
			}
		}
		if v, ok := d["font-size"]; ok {
			if size, ok := composeSize(v); ok {
				m.size = size
			}
		}
	}
	if tag == "font" {
		if v := attr(n, "color"); v != "" {
			m.color = composeColor(v, false)
		}
		if v := strings.TrimSpace(attr(n, "size")); v != "" {
			if k, err := strconv.Atoi(strings.TrimPrefix(v, "+")); err == nil {
				switch {
				case k <= 2 && !strings.HasPrefix(v, "+"):
					m.size = "small"
				case k >= 5 || (strings.HasPrefix(v, "+") && k >= 2):
					m.size = "large"
				default:
					m.size = ""
				}
			}
		}
	}
	return m
}

// alignOf is the alignment an element asks for: "center" or "right", "" when it asks for the start of the line;
// ok is false when it says nothing.
func alignOf(n *html.Node, tag string) (align string, ok bool) {
	v := ""
	if s := attr(n, "style"); s != "" {
		v = strings.ToLower(styleDecls(s)["text-align"])
	}
	if v == "" {
		v = strings.ToLower(strings.TrimSpace(attr(n, "align")))
	}
	if v == "" && tag == "center" {
		v = "center"
	}
	switch v {
	case "center", "-webkit-center", "-moz-center":
		return "center", true
	case "right", "end", "-webkit-right":
		return "right", true
	case "left", "start", "justify":
		return "", true
	}
	return "", false
}
