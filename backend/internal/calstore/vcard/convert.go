// @file convert.go
// @description vCard 3.0 and 4.0 conversion for serving and the sticky X-HARBOUR-* rule for cards.
// Used by: internal/dav (version negotiation), internal/contacts (GET of a card for an iPhone), internal/calstore (Put).
//
// Cards are stored as sent; only the answer is converted. The converter knows the differences that matter to the
// clients Harbour supports and copies every other line as it is, with its raw bytes: iOS and macOS read 3.0 only,
// DAVx5 and Thunderbird ask for 4.0.
package vcard

import (
	"regexp"
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/props"
)

var (
	reBasicRev = regexp.MustCompile(`^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})Z$`)
	reExtRev   = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})Z$`)
)

// Convert returns the card in the other vCard version ("3.0" or "4.0"). The original is not changed; when it already
// has the version, it is returned as it is.
func Convert(root *contentline.Component, version string) *contentline.Component {
	from := versionOf(root)
	if from == version || (version != "3.0" && version != "4.0") {
		return root
	}
	out := root.Clone()
	if v := out.Get("VERSION"); v != nil {
		v.Value = version
	}
	to4 := version == "4.0"
	if !to4 && out.Get("N") == nil {
		// 3.0 requires N; groups made elsewhere often have FN only.
		if fn := out.Get("FN"); fn != nil {
			out.Add(contentline.NewLine("N", contentline.Escape(fn.Text())+";;;;"))
		}
	}
	for _, l := range out.Lines {
		switch l.Name {
		case "X-ADDRESSBOOKSERVER-KIND":
			if to4 {
				l.Name = "KIND"
				l.Value = strings.ToLower(strings.TrimSpace(l.Value))
			}
		case "KIND":
			if !to4 {
				l.Name = "X-ADDRESSBOOKSERVER-KIND"
				l.Value = strings.ToLower(strings.TrimSpace(l.Value))
			}
		case "X-ADDRESSBOOKSERVER-MEMBER":
			if to4 {
				l.Name = "MEMBER"
			}
		case "MEMBER":
			if !to4 {
				l.Name = "X-ADDRESSBOOKSERVER-MEMBER"
			}
		case "BDAY":
			convertBirthday(l, to4)
		case "REV":
			convertRev(l, to4)
		case "PHOTO":
			convertPhoto(l, to4)
		case "TEL":
			if !to4 && len(l.Value) > 4 && strings.EqualFold(l.Value[:4], "tel:") {
				l.Value = l.Value[4:]
			}
		}
		if to4 && hasTypePref(l) || !to4 && l.ParamValues("PREF") != nil {
			convertPref(l, to4)
		}
	}
	return out
}

func versionOf(root *contentline.Component) string {
	return version(root)
}

// convertBirthday maps between Apple's 1604 form (3.0) and the 4.0 truncated date.
func convertBirthday(l *contentline.Line, to4 bool) {
	day, md := parseBirthday(l)
	if day == "" {
		return
	}
	noYear := strings.HasPrefix(day, "--")
	if to4 {
		l.SetParam("X-APPLE-OMIT-YEAR")
		if noYear {
			l.Value = "--" + strings.ReplaceAll(md, "-", "")
		} else {
			l.Value = strings.ReplaceAll(day, "-", "")
		}
		return
	}
	if noYear {
		l.Value = "1604-" + md
		l.SetParam("X-APPLE-OMIT-YEAR", "1604")
	} else {
		l.Value = day
	}
}

// convertRev writes the timestamp in the version's own style: basic for 4.0, extended for 3.0.
func convertRev(l *contentline.Line, to4 bool) {
	v := strings.TrimSpace(l.Value)
	if to4 {
		if m := reExtRev.FindStringSubmatch(v); m != nil {
			l.Value = m[1] + m[2] + m[3] + "T" + m[4] + m[5] + m[6] + "Z"
		}
		return
	}
	if m := reBasicRev.FindStringSubmatch(v); m != nil {
		l.Value = m[1] + "-" + m[2] + "-" + m[3] + "T" + m[4] + ":" + m[5] + ":" + m[6] + "Z"
	}
}

// convertPhoto maps PHOTO;ENCODING=b;TYPE=JPEG:<base64> (3.0) and PHOTO:data:image/jpeg;base64,<base64> (4.0).
func convertPhoto(l *contentline.Line, to4 bool) {
	if to4 {
		enc, ok := l.Param("ENCODING")
		if !ok || !(strings.EqualFold(enc, "b") || strings.EqualFold(enc, "base64")) {
			return
		}
		typ, _ := l.Param("TYPE")
		mime := "image/jpeg"
		if typ != "" {
			mime = "image/" + strings.ToLower(typ)
		}
		l.Value = "data:" + mime + ";base64," + l.Value
		l.SetParam("ENCODING")
		l.SetParam("TYPE")
		return
	}
	const marker = ";base64,"
	if !strings.HasPrefix(strings.ToLower(l.Value), "data:") {
		return
	}
	i := strings.Index(l.Value, marker)
	if i < 0 {
		return
	}
	mime := strings.TrimPrefix(strings.ToLower(l.Value[:i]), "data:")
	typ := strings.ToUpper(strings.TrimPrefix(mime, "image/"))
	l.Value = l.Value[i+len(marker):]
	l.SetParam("ENCODING", "b")
	l.SetParam("TYPE", typ)
}

// hasTypePref reports whether a 3.0 line marks itself preferred with TYPE=pref.
func hasTypePref(l *contentline.Line) bool {
	_, pref := typeParams(l)
	return pref && l.ParamValues("PREF") == nil
}

// convertPref swaps TYPE=pref and PREF=1.
func convertPref(l *contentline.Line, to4 bool) {
	types, _ := typeParams(l)
	if to4 {
		if len(types) == 0 {
			l.SetParam("TYPE")
		} else {
			l.SetParam("TYPE", types...)
		}
		l.SetParam("PREF", "1")
		return
	}
	l.SetParam("PREF")
	l.SetParam("TYPE", append(types, "pref")...)
}

// CarryOver copies every X-HARBOUR-* line of prev that next lacks into next, with its raw bytes, and reports whether
// next changed. Lines that repeat are matched by what identifies them: X-HARBOUR-ROLE by its X-MEMBER, and
// X-HARBOUR-KNOWS-VIA by its X-PERSON. A role is carried only while its member is still listed.
func CarryOver(prev, next *contentline.Component) (changed bool) {
	have := map[string]bool{}
	for _, l := range next.Lines {
		if props.IsHarbour(l.Name) {
			have[lineKey(l)] = true
		}
	}
	members := map[string]bool{}
	for _, l := range memberLines(next) {
		members[strings.TrimSpace(l.Value)] = true
	}
	for _, l := range prev.Lines {
		if !props.IsHarbour(l.Name) || have[lineKey(l)] {
			continue
		}
		if m, ok := l.Param(props.ParamMember); ok && l.Name == props.PropRole && !members[m] {
			continue
		}
		next.Add(l.Clone())
		changed = true
	}
	return changed
}

func lineKey(l *contentline.Line) string {
	for _, p := range []string{props.ParamMember, props.ParamPerson} {
		if v, ok := l.Param(p); ok {
			return l.Name + "|" + v
		}
	}
	return l.Name
}

// revNow is the REV timestamp in the card's own style.
func revNow(root *contentline.Component, now time.Time) string {
	if l := root.Get("REV"); l != nil && strings.Contains(l.Value, "-") {
		return now.UTC().Format("2006-01-02T15:04:05Z")
	}
	if version(root) == "3.0" && root.Get("REV") == nil {
		return now.UTC().Format("2006-01-02T15:04:05Z")
	}
	return now.UTC().Format("20060102T150405Z")
}
