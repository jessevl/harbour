// @file path.go
// @description Parses a request path under /dav/ into a Target, and builds the hrefs of the tree.
// Used by: every handler in internal/dav.
//
// Segments are split on the escaped path and unescaped one by one, so an object name that holds an encoded slash stays
// one segment (and is refused when written). The user segment is a record id; other people's ids are decided by the
// handlers (404), not here.
package dav

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

// Kind says what a path names.
type Kind int

// The kinds of path.
const (
	KindNone       Kind = iota // not a resource of Harbour (404)
	KindRoot                   // /dav/
	KindPrincipals             // /dav/principals/
	KindPrincipal              // /dav/principals/<user>/
	KindHome                   // /dav/calendars/<user>/ or /dav/addressbooks/<user>/
	KindCollection             // a calendar or an address book
	KindObject                 // an event, a card or a home
)

// Home names.
const (
	homeCal  = "calendars"
	homeCard = "addressbooks"
)

// Target is a parsed path.
type Target struct {
	Kind Kind
	Home string // "calendars" or "addressbooks" for homes, collections and objects
	User string
	Seg  string // the collection's name in the home
	Name string // the object's name
}

// kindOfHome is the collection kind stored for a home.
func kindOfHome(home string) string {
	if home == homeCard {
		return "addressbook"
	}
	return "calendar"
}

// parseTarget reads the escaped path of a request ("/dav/..."). ok is false for a malformed path.
func parseTarget(escaped string) Target {
	rest := strings.TrimPrefix(escaped, "/dav")
	if rest == "" || rest == "/" {
		return Target{Kind: KindRoot}
	}
	rest = strings.TrimPrefix(rest, "/")
	trailing := strings.HasSuffix(rest, "/")
	rest = strings.TrimSuffix(rest, "/")
	raw := strings.Split(rest, "/")
	segs := make([]string, len(raw))
	for i, s := range raw {
		u, err := url.PathUnescape(s)
		if err != nil || s == "" || !utf8.ValidString(u) {
			return Target{}
		}
		segs[i] = u
	}
	switch segs[0] {
	case "principals":
		switch len(segs) {
		case 1:
			return Target{Kind: KindPrincipals}
		case 2:
			return Target{Kind: KindPrincipal, User: segs[1]}
		}
	case homeCal, homeCard:
		t := Target{Home: segs[0]}
		switch len(segs) {
		case 2:
			t.Kind, t.User = KindHome, segs[1]
			return t
		case 3:
			t.Kind, t.User, t.Seg = KindCollection, segs[1], segs[2]
			return t
		case 4:
			t.Kind, t.User, t.Seg, t.Name = KindObject, segs[1], segs[2], segs[3]
			// An object path with a trailing slash names nothing.
			if trailing {
				return Target{}
			}
			return t
		}
	}
	return Target{}
}

// escapePath escapes each segment of a path.
func escapePath(p string) string {
	return (&url.URL{Path: p}).EscapedPath()
}

// Hrefs.
const (
	rootHref       = "/dav/"
	principalsHref = "/dav/principals/"
)

func principalHref(user string) string { return principalsHref + user + "/" }
func homeHref(home, user string) string {
	return "/dav/" + home + "/" + user + "/"
}
func collHref(home, user, seg string) string {
	return homeHref(home, user) + escapePath(seg) + "/"
}
func objHref(home, user, seg, name string) string {
	return collHref(home, user, seg) + escapePath(name)
}

// validName checks an object name chosen by a client (dav.md, Addresses).
func validName(name string) bool {
	if name == "" || len(name) > 255 || !utf8.ValidString(name) || strings.ContainsRune(name, '/') {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func unescapeSegment(s string) (string, error) { return url.PathUnescape(s) }
