// @file images.go
// @description Image handling of the tree pass: classify an image URL (cid, data, remote,
// tracker host), hand remote ones to Options.ImageURL, and recognise tracking pixels by their
// declared size or hiding. Kept apart from walk.go so the rules can be read in one place.
// Used by: walk.go.
package sanitize

import (
	"encoding/base64"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

const maxDataImage = 256 << 10

var (
	dataImageRe = regexp.MustCompile(`(?i)^data:image/(png|jpe?g|gif|webp);base64,([A-Za-z0-9+/=]+)$`)
	hiddenRe    = regexp.MustCompile(`(?i)display\s*:\s*none|visibility\s*:\s*hidden`)
)

// imageSrc classifies and rewrites an image URL. tracker is true for open-counting hosts.
func (w *walker) imageSrc(raw string) (out string, ok, tracker bool) {
	l := strings.ToLower(raw)
	if strings.HasPrefix(l, "//") {
		raw = "https:" + raw
		l = "https:" + l
	}
	switch {
	case strings.HasPrefix(l, "cid:"):
		if w.opt.CID == nil {
			return "", false, false
		}
		u, ok := w.opt.CID(raw[4:])
		return u, ok && u != "", false
	case strings.HasPrefix(l, "data:"):
		m := dataImageRe.FindStringSubmatch(raw)
		if m == nil || base64.StdEncoding.DecodedLen(len(m[2])) > maxDataImage {
			return "", false, false
		}
		return raw, true, false
	case strings.HasPrefix(l, "http://"), strings.HasPrefix(l, "https://"):
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return "", false, false
		}
		if isTrackerHost(u) {
			return "", false, true
		}
		p, ok := w.remote(raw)
		return p, ok, false
	}
	return "", false, false
}

// remote registers a remote image and asks the caller for its proxy URL.
func (w *walker) remote(raw string) (string, bool) {
	if w.opt.ImageURL == nil {
		return "", false
	}
	if n, seen := w.imgIdx[raw]; seen {
		p := w.proxied[n]
		return p, p != ""
	}
	n := len(w.images)
	p := w.opt.ImageURL(n, raw)
	w.imgIdx[raw] = n
	w.images = append(w.images, Image{URL: raw})
	w.proxied = append(w.proxied, p)
	return p, p != ""
}

// cssURL is the url() rewriter for styles.
func (w *walker) cssURL(raw string) (string, bool) {
	out, ok, tracker := w.imageSrc(cleanRaw(raw))
	if tracker {
		w.pixels++
	}
	return out, ok
}

// image handles <img>; false means the node must be removed.
func (w *walker) image(n *html.Node) bool {
	var src, srcset, style, width, height string
	hidden := false
	for _, a := range n.Attr {
		switch strings.ToLower(a.Key) {
		case "src":
			src = cleanRaw(a.Val)
		case "srcset":
			srcset = a.Val
		case "style":
			style = a.Val
		case "width":
			width = a.Val
		case "height":
			height = a.Val
		case "hidden":
			hidden = true
		}
	}
	if src == "" {
		if f := strings.Fields(strings.ReplaceAll(srcset, ",", " ")); len(f) > 0 {
			src = cleanRaw(f[0])
		}
	}
	if hidden || hiddenRe.MatchString(style) || isPixel(width, height, style) {
		w.pixels++
		return false
	}
	out, ok, tracker := w.imageSrc(src)
	if tracker {
		w.pixels++
		return false
	}
	if !ok {
		return false
	}
	if i, found := w.imgIdx[normalizeURL(src)]; found {
		w.images[i].Width, w.images[i].Height = max(dimOf(width), 0), max(dimOf(height), 0)
	}
	w.attrs(n)
	n.Attr = append(n.Attr, html.Attribute{Key: "src", Val: out})
	return true
}

func normalizeURL(s string) string {
	if strings.HasPrefix(s, "//") {
		return "https:" + s
	}
	return s
}

// isPixel is true for images declared 1 or 2 pixels in both directions, or 0 in either.
func isPixel(width, height, style string) bool {
	w, h := dimOf(width), dimOf(height)
	for _, decl := range strings.Split(style, ";") {
		name, value, _ := strings.Cut(decl, ":")
		v, err := strconv.ParseFloat(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(value)), "px"), 64)
		if err != nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "width":
			w = int(v)
		case "height":
			h = int(v)
		}
	}
	if w == 0 || h == 0 {
		return true
	}
	return w > 0 && w <= 2 && h > 0 && h <= 2
}

// dimOf parses a pixel dimension; -1 when absent or not in pixels.
func dimOf(s string) int {
	s = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), "px")
	if s == "" {
		return -1
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 {
		return -1
	}
	return v
}
