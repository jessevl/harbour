// @file videolink.go
// @description Finds the address of an event's video call (Teams, Meet, Zoom, Whereby, Jitsi) in its own text: the provider's conference data kept on a connected event, the URL property, the place and the notes, in that order. Only an address on a known service counts, so a Join button never opens an unknown site. Nothing is fetched. The rules are pinned by shared/video-vectors.json, which the frontend's lib/videoLink.ts runs too.
// Used by: internal/calendar (the range's instances and an object's conference link).
package videolink

import (
	"encoding/json"
	"strings"

	"harbour/internal/contentline"
	"harbour/internal/props"
)

// Link is a join address and the service it is on; the zero Link is none.
type Link struct {
	URL     string `json:"url"`
	Service string `json:"service"`
}

// services are the known video services by host; a host matches itself and its subdomains.
var services = []struct{ host, name string }{
	{"teams.microsoft.com", "Teams"}, {"teams.live.com", "Teams"}, {"gov.teams.microsoft.us", "Teams"},
	{"meet.google.com", "Meet"},
	{"zoom.us", "Zoom"}, {"zoomgov.com", "Zoom"},
	{"whereby.com", "Whereby"},
	{"meet.jit.si", "Jitsi"}, {"8x8.vc", "Jitsi"},
}

// Find reads the sources in order (conference, URL, place, notes) and returns the first address on a known service.
func Find(sources ...string) Link {
	for _, s := range sources {
		for _, tok := range strings.FieldsFunc(s, isBreak) {
			if l, ok := check(strings.TrimRight(tok, ".,;:!?")); ok {
				return l
			}
		}
	}
	return Link{}
}

func isBreak(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '<', '>', '"', '\'', '(', ')', '[', ']', '{', '}':
		return true
	}
	return false
}

// check says whether one word is an address on a known service.
func check(tok string) (Link, bool) {
	rest, full := tok, tok
	low := strings.ToLower(tok)
	switch {
	case strings.HasPrefix(low, "https://"):
		rest = tok[len("https://"):]
	case strings.HasPrefix(low, "http://"):
		rest = tok[len("http://"):]
	case strings.Contains(tok, "://"):
		return Link{}, false
	default:
		full = "https://" + tok
	}
	cut := strings.IndexAny(rest, "/?#")
	if cut <= 0 || rest[cut] != '/' || len(strings.TrimRight(rest[cut:], "/")) == 0 {
		return Link{}, false // no host, or no meeting after it
	}
	host := strings.ToLower(rest[:cut])
	if strings.Contains(host, "@") {
		return Link{}, false
	}
	if i := strings.LastIndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	for _, s := range services {
		if host == s.host || strings.HasSuffix(host, "."+s.host) {
			return Link{URL: full, Service: s.name}, true
		}
	}
	return Link{}, false
}

// Of is the video link of one VEVENT: its conference data, then URL, LOCATION and DESCRIPTION.
func Of(c *contentline.Component) Link {
	return Find(Conference(c), text(c, "URL"), text(c, "LOCATION"), text(c, "DESCRIPTION"))
}

// Conference is the join address a provider gave the event, or "": RFC 7986 CONFERENCE, the X-GOOGLE-CONFERENCE and
// X-MICROSOFT-SKYPETEAMSMEETINGURL lines other clients write, and Google's hangoutLink and conferenceData or Microsoft's
// onlineMeeting kept on a connected event (X-HARBOUR-GOOGLE, X-HARBOUR-GRAPH). Several are joined by spaces, so Find
// takes the first on a known service.
func Conference(c *contentline.Component) string {
	var out []string
	for _, name := range []string{"CONFERENCE", "X-GOOGLE-CONFERENCE", "X-MICROSOFT-SKYPETEAMSMEETINGURL"} {
		for _, l := range c.All(name) {
			out = append(out, l.Text())
		}
	}
	for _, l := range c.All(props.PropGoogle) {
		switch field, _ := l.Param(props.ParamField); field {
		case "hangoutLink":
			var s string
			if json.Unmarshal([]byte(l.Text()), &s) == nil {
				out = append(out, s)
			}
		case "conferenceData":
			var cd struct {
				EntryPoints []struct {
					Type string `json:"entryPointType"`
					URI  string `json:"uri"`
				} `json:"entryPoints"`
			}
			if json.Unmarshal([]byte(l.Text()), &cd) == nil {
				for _, e := range cd.EntryPoints {
					if e.Type == "video" {
						out = append(out, e.URI)
					}
				}
			}
		}
	}
	for _, l := range c.All(props.PropGraph) {
		if field, _ := l.Param(props.ParamField); field == "onlineMeeting" {
			var om struct {
				JoinURL string `json:"joinUrl"`
			}
			if json.Unmarshal([]byte(l.Text()), &om) == nil {
				out = append(out, om.JoinURL)
			}
		}
	}
	return strings.Join(out, " ")
}

func text(c *contentline.Component, name string) string {
	if l := c.Get(name); l != nil {
		return l.Text()
	}
	return ""
}
