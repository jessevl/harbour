// @file icons.go
// @description The icons a site's home page names in its head: <link rel="icon">, "shortcut icon", "apple-touch-icon"
// (and its -precomposed form), with their declared sizes, largest first. An icon declared smaller than the minimum is
// left out; one without sizes is tried after the declared ones (an apple-touch-icon is 180 px by convention, an SVG
// scales). Reading stops at <body>.
// Used by: lookup.go.
package logos

import (
	"bytes"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// candidate is one icon a page names.
type candidate struct {
	url  string
	size int // the declared size in pixels; 1<<16 for SVG and "any", 0 when unknown
}

const scalable = 1 << 16

// iconCandidates lists the icons of a page, largest first, each URL once, at most limit of them.
func iconCandidates(page []byte, base *url.URL, minPx, limit int) []candidate {
	z := html.NewTokenizer(bytes.NewReader(page))
	var out []candidate
	seen := map[string]bool{}
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
			continue
		}
		name, hasAttr := z.TagName()
		tag := string(name)
		if tag == "body" {
			break
		}
		if tag != "link" || !hasAttr {
			continue
		}
		attrs := map[string]string{}
		for {
			k, v, more := z.TagAttr()
			attrs[string(k)] = string(v)
			if !more {
				break
			}
		}
		c, ok := linkCandidate(attrs, base)
		if !ok || seen[c.url] || (c.size > 0 && c.size < minPx) {
			continue
		}
		seen[c.url] = true
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].size > out[j].size })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// linkCandidate reads one <link>: whether it is an icon, where it is and how large it says it is.
func linkCandidate(attrs map[string]string, base *url.URL) (candidate, bool) {
	rel := strings.Fields(strings.ToLower(attrs["rel"]))
	touch, icon := false, false
	for _, r := range rel {
		switch r {
		case "apple-touch-icon", "apple-touch-icon-precomposed":
			touch = true
		case "icon":
			icon = true
		}
	}
	href := strings.TrimSpace(attrs["href"])
	if (!touch && !icon) || href == "" {
		return candidate{}, false
	}
	ref, err := url.Parse(href)
	if err != nil {
		return candidate{}, false
	}
	u := base.ResolveReference(ref)
	if u.Scheme != "https" && u.Scheme != "http" {
		return candidate{}, false // data: and the like are not followed
	}
	size := declaredSize(attrs["sizes"])
	svg := strings.EqualFold(strings.TrimSpace(attrs["type"]), "image/svg+xml") || strings.HasSuffix(strings.ToLower(u.Path), ".svg")
	switch {
	case svg:
		size = scalable
	case size == 0 && touch:
		size = 180
	}
	u.Fragment = ""
	return candidate{url: u.String(), size: size}, true
}

// declaredSize is the largest of "16x16 32x32 192x192"; scalable for "any"; 0 when there are none.
func declaredSize(sizes string) int {
	best := 0
	for _, s := range strings.Fields(strings.ToLower(sizes)) {
		if s == "any" {
			return scalable
		}
		w, h, ok := strings.Cut(s, "x")
		if !ok {
			continue
		}
		wi, err1 := strconv.Atoi(w)
		hi, err2 := strconv.Atoi(h)
		if err1 == nil && err2 == nil && min(wi, hi) > best {
			best = min(wi, hi)
		}
	}
	return best
}
