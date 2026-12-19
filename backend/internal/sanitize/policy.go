// @file policy.go
// @description Harbour's mail policy: the element and attribute tables that walk.go applies
// to the parsed tree, and the same tables loaded into a bluemonday policy that re-checks the
// rendered output. Two layers on purpose: the walk rewrites (images, links, styles), and
// bluemonday is the net under it, so a bug in one does not reach the reader.
// Used by: sanitize.go, walk.go.
package sanitize

import (
	"regexp"
	"sync"

	"github.com/microcosm-cc/bluemonday"
)

// allowedElements are kept as they are. Everything else is unwrapped (its text survives) or,
// for dropElements, removed with its content.
var allowedElements = []string{
	"a", "abbr", "acronym", "address", "article", "aside", "b", "big", "blockquote", "br",
	"caption", "center", "cite", "code", "col", "colgroup", "dd", "del", "details", "dfn",
	"div", "dl", "dt", "em", "figcaption", "figure", "font", "footer", "h1", "h2", "h3", "h4",
	"h5", "h6", "header", "hr", "i", "img", "ins", "kbd", "li", "main", "mark", "nav", "ol", "p",
	"pre", "q", "s", "samp", "section", "small", "span", "strike", "strong", "style", "sub",
	"summary", "sup", "table", "tbody", "td", "tfoot", "th", "thead", "tr", "tt", "u", "ul",
	"var", "wbr",
}

// dropElements are removed together with everything inside them.
var dropElements = map[string]bool{
	"script": true, "iframe": true, "frame": true, "frameset": true, "object": true,
	"embed": true, "applet": true, "portal": true, "noscript": true, "template": true,
	"svg": true, "math": true, "title": true, "textarea": true, "select": true, "option": true,
	"optgroup": true, "input": true, "datalist": true, "audio": true, "video": true,
	"source": true, "track": true, "canvas": true, "meta": true, "link": true, "base": true,
	"noembed": true, "noframes": true, "xmp": true, "plaintext": true, "area": true,
	"param": true, "bgsound": true, "dialog": true, "slot": true, "listing": true,
	"keygen": true, "isindex": true, "menu": true, "output": true, "progress": true, "meter": true,
}

var (
	reNum    = regexp.MustCompile(`^\d{1,4}(%|px)?$`)
	reColor  = regexp.MustCompile(`^#?[A-Za-z0-9]{1,20}$`)
	reAlign  = regexp.MustCompile(`^(?i)(left|right|center|justify|top|middle|bottom|baseline)$`)
	reDir    = regexp.MustCompile(`^(?i)(ltr|rtl|auto)$`)
	reLang   = regexp.MustCompile(`^[A-Za-z0-9-]{1,20}$`)
	reClass  = regexp.MustCompile(`^[A-Za-z0-9_ -]{0,200}$`)
	reFace   = regexp.MustCompile(`^[A-Za-z0-9 ,_'-]{1,100}$`)
	reBlank  = regexp.MustCompile(`^_blank$`)
	reRel    = regexp.MustCompile(`^noopener noreferrer$`)
	reOlType = regexp.MustCompile(`^[1aAiI]$`)
	reNowrap = regexp.MustCompile(`^(?i)(|nowrap)$`)
	reStyle  = regexp.MustCompile(`^[^<>\\]*$`)
)

// attrRules maps element ("" for every element) to allowed attributes and the pattern their
// value must match; a nil pattern accepts any value (URL attributes are checked by bluemonday
// and by walk.go).
var attrRules = map[string]map[string]*regexp.Regexp{
	"": {
		"class": reClass, "title": nil, "lang": reLang, "dir": reDir, "style": reStyle, "align": reAlign,
	},
	"a":        {"href": nil, "target": reBlank, "rel": reRel},
	"img":      {"src": nil, "alt": nil, "width": reNum, "height": reNum, "border": reNum, "hspace": reNum, "vspace": reNum},
	"table":    {"width": reNum, "height": reNum, "bgcolor": reColor, "background": nil, "border": reNum, "cellpadding": reNum, "cellspacing": reNum, "valign": reAlign},
	"tr":       {"bgcolor": reColor, "background": nil, "valign": reAlign, "height": reNum},
	"td":       {"bgcolor": reColor, "background": nil, "valign": reAlign, "width": reNum, "height": reNum, "colspan": reNum, "rowspan": reNum, "nowrap": reNowrap},
	"th":       {"bgcolor": reColor, "background": nil, "valign": reAlign, "width": reNum, "height": reNum, "colspan": reNum, "rowspan": reNum, "nowrap": reNowrap},
	"col":      {"span": reNum, "width": reNum},
	"colgroup": {"span": reNum, "width": reNum},
	"div":      {"bgcolor": reColor, "background": nil},
	"font":     {"color": reColor, "face": reFace, "size": reNum},
	"hr":       {"width": reNum, "size": reNum},
	"ol":       {"start": reNum, "type": reOlType},
	"li":       {"value": reNum},
}

// attrAllowed reports whether attribute name with value is allowed on tag.
func attrAllowed(tag, name, value string) bool {
	for _, key := range [2]string{"", tag} {
		if re, ok := attrRules[key][name]; ok {
			return re == nil || re.MatchString(value)
		}
	}
	return false
}

// policy is the bluemonday net. It is built once; bluemonday policies are safe for
// concurrent use after construction.
var policy = sync.OnceValue(func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	// The style element is allowed only because walk.go has already reduced its content;
	// bluemonday refuses style without AllowUnsafe and passes its text through untouched.
	p.AllowUnsafe(true)
	p.AllowElements(allowedElements...)
	for tag, attrs := range attrRules {
		for name, re := range attrs {
			a := p.AllowAttrs(name)
			if re != nil {
				a = a.Matching(re)
			}
			if tag == "" {
				a.Globally()
			} else {
				a.OnElements(tag)
			}
		}
	}
	p.AllowURLSchemes("http", "https", "mailto", "tel")
	p.AllowDataURIImages()
	p.AllowRelativeURLs(true)
	p.RequireParseableURLs(true)
	return p
})
