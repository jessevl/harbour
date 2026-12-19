// @file readdoc.go
// @description The reader's document (docs/api/mail.md "Reading", point 3): the sanitized fragment wrapped in a whole page for the sandboxed iframe, with the Content-Security-Policy, Harbour's base style (Literata, the theme's paper and ink as plain colours) and the server's estimate of the page's height at a 680 px column.
// Used by: routes_read.go.
//
// The frame runs without allow-same-origin, so nobody can measure it from outside. Two things size it: the estimate
// from the text (about 80 characters to a line of 26 px) and the images' declared sizes, which is where it starts, and
// then the page's own height, which one fixed script file (the only script the policy allows)
// posts to the reader after load and whenever the content changes size (a picture arriving, a font, a new width).
//
// The same script fits a mail that is wider than the frame (a newsletter's 600 px table on a phone): it scales the body
// down with CSS zoom until it fits, to half size at most, and posts the width the mail then needs, so the reader makes
// the frame that wide and lets it scroll sideways in place of cutting it off. Sizes are read at zoom 1 and scaled, as
// browsers disagree about what offsetHeight and scrollHeight say under zoom.
package mail

import (
	"html"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/sanitize"
)

const (
	columnWidth = 680
	lineChars   = 80
	lineHeight  = 26
	pagePadding = 48
	minHeight   = 120
	maxHeight   = 30000
)

// themeColours are the paper and ink of Frameer's two themes, written out because the document cannot read the app's
// custom properties (it is a separate page).
var themeColours = map[string][2]string{
	"light": {"#FFFFFF", "#1C1B1A"},
	"dark":  {"#171515", "#F2EEE9"},
}

var originRe = regexp.MustCompile(`^https?://[A-Za-z0-9.\-]+(:[0-9]{1,5})?$`)

// cspOrigin returns origin if it is a plain scheme://host[:port], else "" (a Host header is user input and ends up
// in a policy).
func cspOrigin(origin string) string {
	origin = strings.TrimRight(origin, "/")
	if originRe.MatchString(origin) {
		return origin
	}
	return ""
}

// measureScript tells the reader how tall the page really is. It is served as one file (GET /api/mail/measure.js) and the
// policy allows that address and nothing else (an inline script would not run: the reader's own policy is inherited by
// a srcdoc frame and allows scripts from its origin only), so a script in a mail, were the sanitizer ever to miss one,
// would not run. The frame has no allow-same-origin: this script reaches nothing but its own page and a postMessage.
const measurePath = "/api/mail/measure.js"

// M is the smallest the script scales a wide mail to; past it the mail scrolls sideways.
const measureScript = `(function(){var d=document,M=0.5,lh=0,lw=0;function s(){var b=d.body,e=d.documentElement;` +
	`b.style.zoom='';var a=e.clientWidth,w=e.scrollWidth,h=Math.max(b.offsetHeight,b.scrollHeight),z=1;` +
	`if(a>0&&w>a+1){z=Math.max(M,a/w);b.style.zoom=String(z)}` +
	`var n=Math.ceil(h*z),m=z<1?Math.ceil(w*z):0;if(n!==lh||m!==lw){lh=n;lw=m;parent.postMessage({harbourMailHeight:n,harbourMailWidth:m},'*')}}` +
	`if(window.ResizeObserver){new ResizeObserver(s).observe(d.body)}` +
	`addEventListener('load',s);addEventListener('resize',s);d.addEventListener('load',s,true);s()})()`

// buildDocument wraps a sanitized fragment in the reader's page.
func buildDocument(fragment, origin, theme string) string {
	colours, ok := themeColours[theme]
	if !ok {
		colours = themeColours["light"]
	}
	origin = cspOrigin(origin)
	scriptSrc := "'none'"
	if origin != "" {
		scriptSrc = origin + measurePath
	}
	csp := "default-src 'none'; script-src " + scriptSrc + "; img-src " + origin + "/api/mail/img/ data:; style-src 'unsafe-inline'; font-src " + origin + "/fonts/; base-uri 'none'; form-action 'none'"
	var b strings.Builder
	b.WriteString(`<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="`)
	b.WriteString(html.EscapeString(csp))
	b.WriteString(`"><meta name="viewport" content="width=device-width, initial-scale=1"><style>`)
	if origin != "" {
		b.WriteString(`@font-face{font-family:'Literata Variable';font-style:normal;font-weight:200 900;font-display:swap;src:url(` + origin + `/fonts/literata-variable.woff2) format('woff2')}`)
	}
	if theme == "dark" && designedMail(fragment) {
		b.WriteString(invertedCSS)
	} else {
		b.WriteString(`html{background:` + colours[0] + `;color:` + colours[1] + `}`)
	}
	b.WriteString(`body{margin:0;padding:24px;max-width:` + "680px" + `;font:16px/1.6 'Literata Variable',ui-serif,Georgia,'Times New Roman',serif;overflow-wrap:anywhere}`)
	// A phone's frame runs to the screen's edges, so the page keeps the reader's own 16 px margin there, not 24 px.
	b.WriteString(`@media (max-width:480px){body{padding:16px}}`)
	b.WriteString(`img{max-width:100%;height:auto}table{max-width:100%}a{color:inherit;text-decoration:underline}`)
	b.WriteString(`blockquote{margin:0 0 0 .5em;padding-left:1em;border-left:2px solid currentColor;opacity:.75}details>summary{cursor:pointer;opacity:.6}`)
	b.WriteString(`</style></head><body>`)
	b.WriteString(fragment)
	if origin != "" {
		b.WriteString(`<script src="` + origin + measurePath + `"></script>`)
	}
	b.WriteString(`</body></html>`)
	return b.String()
}

// inlinePictureHeight is what one picture inside a mail adds to the estimate (its size is not known without decoding it).
const inlinePictureHeight = 380

// estimateHeight guesses the document's height in CSS pixels at a 680 px column.
func estimateHeight(text string, images []sanitize.Image) int {
	h := pagePadding
	for _, line := range strings.Split(text, "\n") {
		n := len([]rune(strings.TrimSpace(line)))
		switch {
		case n == 0:
			h += lineHeight / 2
		default:
			h += ((n + lineChars - 1) / lineChars) * lineHeight
		}
	}
	for _, im := range images {
		ih := im.Height
		if ih <= 0 {
			ih = 200
		}
		if im.Width > columnWidth {
			ih = ih * columnWidth / im.Width
		}
		h += ih
	}
	return min(max(h, minHeight), maxHeight)
}

// attachmentsOf lists a message's attachments from the cache; a message that is not cached shows none until it is
// opened (a thread answer never waits on the provider).
func (s *Service) attachmentsOf(m *core.Record) []AttachmentView {
	if !m.GetBool("hasAttachments") {
		return []AttachmentView{}
	}
	raw, ok := s.cache.Get(m.Id)
	if !ok {
		return []AttachmentView{}
	}
	if list := AttachmentList(raw); list != nil {
		return list
	}
	return []AttachmentView{}
}
