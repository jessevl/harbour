// @file invariants_test.go
// @description The general output invariants of the sanitizer (design §7), shared by the
// hostile corpus and FuzzSanitize: no active element, no event handler attribute, no script
// scheme, no remote URL where the browser would fetch, and styles that stay inside the allow
// list. Checked on the tokens, so text that merely mentions a word is not a violation.
// Used by: hostile_test.go, fuzz_test.go.
package sanitize

import (
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

var rawBad = []string{
	"<script", "<iframe", "<frame", "<object", "<embed", "<applet", "<form", "<input",
	"<button", "<textarea", "<select", "<base", "<meta", "<link", "<svg", "<math",
	"<template", "<video", "<audio", "javascript:", "vbscript:", "data:text",
}

var cssBad = []string{
	"position:", "z-index", "expression(", "behavior:", "-moz-binding", "@import", "@font-face",
}

var (
	remoteURLRe = regexp.MustCompile(`(?i)(https?:)?//`)
	cssURLRe    = regexp.MustCompile(`(?i)url\(\s*["']?([^"')]*)`)
)

func okImageURL(u string) bool {
	return strings.HasPrefix(u, "/api/mail/img/") || strings.HasPrefix(u, "/api/mail/att/") ||
		strings.HasPrefix(u, "data:image/")
}

// checkRaw is the string-level check the corpus applies to its whole output.
func checkRaw(t testing.TB, out string) {
	t.Helper()
	l := strings.ToLower(out)
	for _, b := range append(append([]string{}, rawBad...), cssBad...) {
		if strings.Contains(l, b) {
			t.Errorf("output contains %q:\n%s", b, clip(out))
		}
	}
}

// checkInvariants tokenizes out and checks every tag, attribute and style.
func checkInvariants(t testing.TB, out string) {
	t.Helper()
	l := strings.ToLower(out)
	for _, b := range rawBad {
		if strings.Contains(l, b) {
			t.Errorf("output contains %q:\n%s", b, clip(out))
		}
	}
	z := html.NewTokenizer(strings.NewReader(out))
	inStyle := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			return
		case html.TextToken:
			if inStyle {
				checkCSS(t, string(z.Text()), out)
			}
		case html.EndTagToken:
			inStyle = false
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			tag := string(name)
			if !allowedSet[tag] {
				t.Errorf("tag <%s> in output:\n%s", tag, clip(out))
			}
			inStyle = tag == "style"
			for hasAttr {
				var k, v []byte
				k, v, hasAttr = z.TagAttr()
				checkAttr(t, tag, string(k), string(v), out)
			}
		}
	}
}

func checkAttr(t testing.TB, tag, k, v, out string) {
	t.Helper()
	lv := strings.ToLower(v)
	switch {
	case strings.HasPrefix(k, "on"):
		t.Errorf("attribute %s on <%s>:\n%s", k, tag, clip(out))
	case k == "href":
		if !(strings.HasPrefix(lv, "http://") || strings.HasPrefix(lv, "https://") ||
			strings.HasPrefix(lv, "mailto:") || strings.HasPrefix(lv, "tel:")) {
			t.Errorf("href %q:\n%s", v, clip(out))
		}
	case k == "src" || k == "background" || k == "poster" || k == "srcset" || k == "action" || k == "formaction" || k == "ping":
		if !okImageURL(v) || k == "srcset" || k == "action" || k == "formaction" || k == "ping" {
			t.Errorf("%s=%q on <%s>:\n%s", k, v, tag, clip(out))
		}
	case k == "style":
		checkCSS(t, v, out)
	}
}

func checkCSS(t testing.TB, css, out string) {
	t.Helper()
	l := strings.ToLower(css)
	for _, b := range cssBad {
		if strings.Contains(l, b) {
			t.Errorf("css contains %q: %s", b, clip(css))
		}
	}
	for _, m := range cssURLRe.FindAllStringSubmatch(css, -1) {
		if !okImageURL(m[1]) {
			t.Errorf("css url(%q):\n%s", m[1], clip(out))
		}
	}
	if remoteURLRe.MatchString(strings.ReplaceAll(l, "/api/mail/img/", "")) && strings.Contains(l, "url(") {
		t.Errorf("remote url in css: %s", clip(css))
	}
}

func clip(s string) string {
	if len(s) > 3000 {
		return s[:3000] + "…"
	}
	return s
}
