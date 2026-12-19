// @file text.go
// @description Turns a message's text into the paragraphs and sentences the rules read: quoted text, reply headers and signatures are removed, forwarded blocks are kept without their header lines, bullets and sentence ends are found.
//
// Rules 1 and 2 of the header in extract.go. Text beyond maxText bytes is not read.
package extract

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxText is how much of a message's text is read (the first 256 KiB).
const maxText = 256 << 10

var textNormalizer = strings.NewReplacer("\r\n", "\n", "\r", "\n", "’", "'", "‘", "'", " ", " ", " ", " ", " ", " ")

// sentence is one sentence of a message with the paragraph it stands in.
type sentence struct {
	text string
	para int
}

var forwardMarkers = []string{"forwarded message", "begin forwarded message", "doorgestuurd bericht", "doorgestuurd:"}

var forwardHeaders = []string{"from:", "date:", "subject:", "to:", "cc:", "van:", "datum:", "onderwerp:", "aan:"}

func hasPrefixFold(s string, prefixes ...string) bool {
	t := strings.TrimSpace(s)
	longest := 0
	for _, p := range prefixes {
		longest = max(longest, len(p))
	}
	// only the start of a line is read, so a long paragraph is not lower-cased whole
	if len(t) > 4*longest {
		t = t[:4*longest]
	}
	l := strings.ToLower(t)
	for _, p := range prefixes {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	return false
}

// cleanText removes quoted text, a reply header and everything after it, and the signature; it keeps forwarded blocks
// without their header lines.
func cleanText(raw string) string {
	if len(raw) > maxText {
		raw = raw[:maxText]
	}
	raw = strings.ToValidUTF8(textNormalizer.Replace(raw), "")
	lines := strings.Split(raw, "\n")
	out := make([]string, 0, len(lines))
	inForwardHeader := false
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if strings.TrimRight(line, " \t") == "--" || line == "-- " {
			break
		}
		if isReplyHeader(lines, i) {
			break
		}
		if isForwardMarker(trim) {
			inForwardHeader = true
			continue
		}
		if inForwardHeader {
			if hasPrefixFold(trim, forwardHeaders...) {
				continue
			}
			if trim != "" {
				inForwardHeader = false
			}
		}
		if strings.HasPrefix(trim, ">") {
			continue
		}
		out = append(out, trim)
	}
	return strings.Join(out, "\n")
}

func isForwardMarker(trim string) bool {
	if !hasPrefixFold(trim, "----", "begin forwarded") {
		return false
	}
	l := strings.ToLower(trim)
	if strings.HasPrefix(l, "----") || strings.HasPrefix(l, "begin forwarded") {
		for _, m := range forwardMarkers {
			if strings.Contains(l, m) {
				return true
			}
		}
	}
	return false
}

// isReplyHeader recognises "On … wrote:", "Op … schreef …:", an original-message rule and an Outlook header block.
func isReplyHeader(lines []string, i int) bool {
	t := strings.TrimSpace(lines[i])
	if !hasPrefixFold(t, "-----", "on ", "op ", "from:", "van:") {
		return false // nearly every line: no need to lower-case it
	}
	l := strings.ToLower(t)
	if strings.HasPrefix(l, "-----") && (strings.Contains(l, "original message") || strings.Contains(l, "oorspronkelijk")) {
		return true
	}
	if strings.HasPrefix(l, "on ") || strings.HasPrefix(l, "op ") {
		joined := l
		if !strings.HasSuffix(joined, ":") && i+1 < len(lines) {
			joined += " " + strings.ToLower(strings.TrimSpace(lines[i+1]))
		}
		if strings.HasSuffix(joined, ":") && (strings.Contains(joined, " wrote") || strings.Contains(joined, " schreef") || strings.Contains(joined, " geschreven")) {
			return true
		}
	}
	if strings.HasPrefix(l, "from:") || strings.HasPrefix(l, "van:") {
		for k := i + 1; k < len(lines) && k <= i+4; k++ {
			if hasPrefixFold(lines[k], "sent:", "verzonden:") {
				return true
			}
		}
	}
	return false
}

var abbreviations = set(`dr. mr. mrs. ms. st. a.s. o.a. i.v.m. n.a.v. e.g. i.e.`)

var bulletPrefixes = []string{"- ", "* ", "• ", "– "}

func isBullet(line string) bool {
	for _, p := range bulletPrefixes {
		if strings.HasPrefix(line, p) {
			return true
		}
	}
	return false
}

// splitSentences cuts cleaned text into sentences: paragraphs at blank lines, bullet lines on their own, sentence ends
// at . ! ? followed by a space and an upper-case letter or a digit.
func splitSentences(text string) []sentence {
	var out []sentence
	para := 0
	var unit []string
	flush := func() {
		if len(unit) == 0 {
			return
		}
		joined := collapseSpace(unit)
		unit = unit[:0]
		for _, s := range splitUnit(joined) {
			out = append(out, sentence{text: s, para: para})
		}
	}
	for _, line := range strings.Split(text, "\n") {
		switch {
		case line == "":
			flush()
			para++
		case isBullet(line):
			flush()
			unit = append(unit, strings.TrimSpace(line[strings.IndexByte(line, ' ')+1:]))
		default:
			unit = append(unit, line)
		}
	}
	flush()
	return out
}

func splitUnit(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if c := s[i]; c != '.' && c != '!' && c != '?' {
			continue
		}
		j := i + 1
		for j < len(s) && (s[j] == '.' || s[j] == '!' || s[j] == '?' || s[j] == '"' || s[j] == ')' || s[j] == '\x27') {
			j++
		}
		if j >= len(s) {
			break
		}
		if s[j] != ' ' {
			i = j - 1
			continue
		}
		k := j
		for k < len(s) && s[k] == ' ' {
			k++
		}
		if k >= len(s) {
			break
		}
		if r, _ := utf8.DecodeRuneInString(s[k:]); !unicode.IsUpper(r) && !unicode.IsDigit(r) {
			i = j - 1
			continue
		}
		if s[i] == '.' && isAbbreviation(s[:i+1]) {
			i = j - 1
			continue
		}
		if t := strings.TrimSpace(s[start:j]); t != "" {
			out = append(out, t)
		}
		start = k
		i = k - 1
	}
	if t := strings.TrimSpace(s[start:]); t != "" {
		out = append(out, t)
	}
	return out
}

func isAbbreviation(upto string) bool {
	i := strings.LastIndexAny(upto, " (\"")
	w := strings.ToLower(upto[i+1:])
	return abbreviations[w]
}

// collapseSpace joins lines with single spaces and drops every run of white space: strings.Join(strings.Fields(strings.Join(lines, " ")), " ") in one allocation.
func collapseSpace(lines []string) string {
	n := 0
	for _, l := range lines {
		n += len(l) + 1
	}
	var buf strings.Builder
	buf.Grow(n)
	pending := false // white space seen since the last word
	for _, line := range lines {
		pending = pending || buf.Len() > 0 // a line break counts as white space
		for i := 0; i < len(line); {
			c := line[i]
			size := 1
			space := c == ' ' || c >= '\t' && c <= '\r'
			if c >= utf8.RuneSelf {
				var r rune
				r, size = utf8.DecodeRuneInString(line[i:])
				space = unicode.IsSpace(r)
			}
			if space {
				pending = pending || buf.Len() > 0
			} else {
				if pending {
					buf.WriteByte(' ')
					pending = false
				}
				buf.WriteString(line[i : i+size])
			}
			i += size
		}
	}
	return buf.String()
}
