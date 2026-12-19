// @file imip.go
// @description Reads a text/calendar part of a message for its iMIP method and its event: an invitation (REQUEST) or a cancellation (CANCEL) is the message's one finding; a REPLY is the organizer's own data and is not read here.
//
// A deliberately small reader: only METHOD, UID, SUMMARY, DTSTART, DTEND and ORGANIZER of the first VEVENT, with line
// unfolding. Times with a TZID or floating are kept as written; UTC times are converted to the household's zone.
package extract

import (
	"strings"
	"time"
)

type icalEvent struct {
	method, uid, summary, organizer string
	start, end                      string // wall-clock value or date
}

func unfold(s string) []string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t")) && len(out) > 0 {
			out[len(out)-1] += l[1:]
			continue
		}
		out = append(out, l)
	}
	return out
}

// icalMethod is the METHOD of a calendar part, upper case, or "".
func icalMethod(s string) string {
	for _, l := range unfold(s) {
		if v, ok := strings.CutPrefix(strings.ToUpper(l), "METHOD:"); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func parseICal(s string, loc *time.Location) (icalEvent, bool) {
	var ev icalEvent
	in, seen := false, false
	for _, l := range unfold(s) {
		name, value, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		prop, params, _ := strings.Cut(name, ";")
		prop = strings.ToUpper(prop)
		switch {
		case prop == "METHOD":
			ev.method = strings.ToUpper(strings.TrimSpace(value))
		case prop == "BEGIN" && strings.EqualFold(value, "VEVENT"):
			if !seen {
				in, seen = true, true
			}
		case prop == "END" && strings.EqualFold(value, "VEVENT"):
			in = false
		case !in:
		case prop == "UID":
			ev.uid = strings.TrimSpace(value)
		case prop == "SUMMARY":
			ev.summary = strings.TrimSpace(strings.NewReplacer(`\,`, ",", `\;`, ";", `\n`, " ", `\N`, " ", `\\`, `\`).Replace(value))
		case prop == "DTSTART":
			ev.start = icalTime(value, params, loc)
		case prop == "DTEND":
			ev.end = icalTime(value, params, loc)
		case prop == "ORGANIZER":
			ev.organizer = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(value, "mailto:"), "MAILTO:")))
		}
	}
	return ev, ev.uid != "" && ev.start != ""
}

func icalTime(v, params string, loc *time.Location) string {
	v = strings.TrimSpace(v)
	if len(v) == 8 {
		if t, err := time.Parse("20060102", v); err == nil {
			return t.Format(dateLayout)
		}
		return ""
	}
	if strings.HasSuffix(v, "Z") {
		if t, err := time.Parse("20060102T150405Z", v); err == nil {
			return t.In(loc).Format(wallLayout)
		}
		return ""
	}
	if t, err := time.Parse("20060102T150405", v); err == nil {
		return t.Format(wallLayout)
	}
	return ""
}

// invite makes the finding of a message with an iMIP REQUEST or CANCEL; none otherwise. A cancellation is offered only
// for an event the reader stores with that UID; an invitation for a day already past is not offered.
func (a *analysis) invite() (Finding, bool) {
	if a.m.Calendar == nil {
		return Finding{}, false
	}
	ev, ok := parseICal(*a.m.Calendar, a.loc)
	if !ok || (ev.method != "REQUEST" && ev.method != "CANCEL") {
		return Finding{}, false
	}
	var stored *ExistingEvent
	for i := range a.cx.Events {
		if a.cx.Events[i].UID == ev.uid {
			stored = &a.cx.Events[i]
			break
		}
	}
	if ev.method == "CANCEL" && stored == nil {
		return Finding{}, false
	}
	d, okDay := parseDay(ev.start[:min(len(ev.start), 10)])
	if ev.method == "REQUEST" && okDay && d.Before(a.refDay) {
		return Finding{}, false
	}
	title := ev.summary
	if title == "" {
		title = "Invitation"
	}
	f := Finding{Kind: KindInvite, Message: a.m.ID, State: StateOffered, Confidence: 1,
		Key:    "invite|" + ev.start[:min(len(ev.start), 10)] + "|" + ev.uid,
		Invite: &InviteData{Method: ev.method, UID: ev.uid, Title: title, Start: ev.start, Organizer: ev.organizer}}
	if ev.end != "" {
		f.Invite.End = ptr(ev.end)
	}
	if ev.method == "REQUEST" && stored != nil && stored.Start == ev.start && stored.End == ev.end {
		f.State = StateKnown
	}
	return f, true
}
