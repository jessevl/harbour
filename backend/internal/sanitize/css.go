// @file css.go
// @description The CSS filter: style attributes and <style> elements pass through a property
// allow list, values are checked for anything that executes or fetches, and every url() is
// handed to the image rewriter. bluemonday's own style handling is not used because it cannot
// rewrite url() values or keep rules in <style> elements.
// Used by: walk.go.
package sanitize

import (
	"regexp"
	"strings"
)

// allowedProps is the property allow list (design §2.7). A trailing "-" is a prefix.
var allowedProps = map[string]bool{
	"color": true, "background": true, "background-color": true, "background-image": true,
	"background-repeat": true, "background-position": true, "background-size": true,
	"font": true, "font-": true, "text-align": true, "text-decoration": true,
	"text-transform": true, "text-indent": true, "text-shadow": false, "letter-spacing": true,
	"word-spacing": true, "white-space": true, "word-break": true, "overflow-wrap": true,
	"word-wrap": true, "margin": true, "margin-": true, "padding": true, "padding-": true,
	"border": true, "border-": true, "width": true, "max-width": true, "min-width": true,
	"height": true, "max-height": true, "min-height": true, "display": true,
	"vertical-align": true, "line-height": true, "list-style": true, "list-style-type": true,
	"table-layout": true, "border-collapse": true, "border-spacing": true, "empty-cells": true,
	"caption-side": true, "direction": true, "float": true, "clear": true, "box-sizing": true,
}

func propAllowed(name string) bool {
	if allowedProps[name] {
		return true
	}
	for p, ok := range allowedProps {
		if ok && strings.HasSuffix(p, "-") && strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

var (
	urlFuncRe   = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]*)"|'([^']*)'|([^)'"\s]*))\s*\)`)
	funcNameRe  = regexp.MustCompile(`(?i)([a-z_-][a-z0-9_-]*)\s*\(`)
	badValueRe  = regexp.MustCompile(`(?i)expression|javascript|vbscript|behavior|binding|@|<|>|\|\bvw\b|\d(vw|vh|vmin|vmax)\b`)
	negMarginRe = regexp.MustCompile(`(^|[\s(,])-\s*[0-9.]`)
)

var allowedFuncs = map[string]bool{
	"rgb": true, "rgba": true, "hsl": true, "hsla": true, "calc": true, "url": true,
	"min": true, "max": true, "clamp": true,
}

// URLFunc rewrites one CSS url() target. ok false drops the declaration.
type urlFunc func(raw string) (rewritten string, ok bool)

// splitTop splits s at sep outside quotes and parentheses.
func splitTop(s string, sep byte) []string {
	var parts []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			if depth > 0 {
				depth--
			}
		case c == sep && depth == 0:
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

func stripComments(s string) string {
	for {
		i := strings.Index(s, "/*")
		if i < 0 {
			return s
		}
		j := strings.Index(s[i+2:], "*/")
		if j < 0 {
			return s[:i]
		}
		s = s[:i] + " " + s[i+2+j+2:]
	}
}

// sanitizeDecls filters a declaration list (the content of a style attribute or one rule).
func sanitizeDecls(s string, rewrite urlFunc) string {
	var out []string
	for _, d := range splitTop(stripComments(s), ';') {
		name, value, ok := strings.Cut(d, ":")
		if !ok {
			continue
		}
		name = strings.ToLower(strings.TrimSpace(name))
		value = strings.TrimSpace(value)
		if name == "" || value == "" || !propAllowed(name) {
			continue
		}
		v, ok := sanitizeValue(name, value, rewrite)
		if !ok {
			continue
		}
		out = append(out, name+":"+v)
	}
	return strings.Join(out, ";")
}

func sanitizeValue(name, value string, rewrite urlFunc) (string, bool) {
	important := ""
	if i := strings.LastIndex(value, "!"); i >= 0 && strings.EqualFold(strings.TrimSpace(value[i+1:]), "important") {
		important = " !important"
		value = strings.TrimSpace(value[:i])
	}
	if strings.ContainsAny(value, "{}") || badValueRe.MatchString(value) {
		return "", false
	}
	if strings.HasPrefix(name, "margin") && negMarginRe.MatchString(value) {
		return "", false
	}
	if name == "display" && strings.EqualFold(value, "none") {
		return "", false
	}
	for _, m := range funcNameRe.FindAllStringSubmatch(value, -1) {
		if !allowedFuncs[strings.ToLower(m[1])] {
			return "", false
		}
	}
	urlCount := len(urlFuncRe.FindAllString(value, -1))
	if strings.Count(strings.ToLower(value), "url(") != urlCount {
		return "", false // a url( the pattern could not parse
	}
	if urlCount > 0 {
		if !strings.HasPrefix(name, "background") && name != "list-style" {
			return "", false
		}
		failed := false
		value = urlFuncRe.ReplaceAllStringFunc(value, func(m string) string {
			sm := urlFuncRe.FindStringSubmatch(m)
			raw := sm[1] + sm[2] + sm[3]
			if rewrite == nil {
				failed = true
				return ""
			}
			r, ok := rewrite(raw)
			if !ok || strings.ContainsAny(r, `"'()<>\ `) {
				failed = true
				return ""
			}
			return `url("` + r + `")`
		})
		if failed {
			return "", false
		}
	}
	if strings.Contains(urlFuncRe.ReplaceAllString(value, ""), ":") {
		return "", false // a nested declaration ("background: position:0") is never valid
	}
	return value + important, true
}

var (
	selectorRe = regexp.MustCompile(`^[A-Za-z0-9\s.#,>+~:*_\-\[\]="'()^$|]*$`)
	mediaRe    = regexp.MustCompile(`^@media[A-Za-z0-9\s:(),.\-/]*$`)
)

// sanitizeSheet filters the text of a <style> element: plain rules and @media blocks are
// kept, every other at-rule (@import, @font-face, @charset, @keyframes, ...) is dropped.
func sanitizeSheet(s string, rewrite urlFunc, depth int) string {
	s = stripComments(s)
	var b strings.Builder
	for {
		s = strings.TrimSpace(s)
		if s == "" {
			break
		}
		i := indexTop(s, "{;")
		if i < 0 {
			break
		}
		prelude := strings.TrimSpace(s[:i])
		if s[i] == ';' { // a statement at-rule such as @import
			s = s[i+1:]
			continue
		}
		end := matchBrace(s, i)
		body := s[i+1 : end]
		if end < len(s) {
			end++
		}
		s = s[end:]
		switch {
		case strings.HasPrefix(prelude, "@"):
			if depth == 0 && mediaRe.MatchString(prelude) && !strings.Contains(strings.ToLower(prelude), "expression") {
				if inner := sanitizeSheet(body, rewrite, depth+1); inner != "" {
					b.WriteString(prelude + "{" + inner + "}")
				}
			}
		case selectorRe.MatchString(prelude) && prelude != "":
			if decls := sanitizeDecls(body, rewrite); decls != "" {
				b.WriteString(prelude + "{" + decls + "}")
			}
		}
	}
	return b.String()
}

// indexTop finds the first of chars outside quotes, or -1.
func indexTop(s, chars string) int {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case strings.IndexByte(chars, c) >= 0:
			return i
		}
	}
	return -1
}

// matchBrace returns the index of the brace closing the one at open, or len(s).
func matchBrace(s string, open int) int {
	depth := 0
	var quote byte
	for i := open; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(s)
}
