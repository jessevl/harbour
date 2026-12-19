// @file mapevent_push.go
// @description iCalendar to Google events: the master's payload (what Google can express), each override's payload, the recurrence lines Google keeps and the instances an EXDATE cancels, for the push of an event changed in Harbour; and the comparison with what Google holds, so only what changed is sent.
// Used by: pushevent.go.
//
// Attendees and the organizer are never sent: a write that carries them can send invitations, and a person editing a private
// line of their own must not trigger that (the writes also ask for sendUpdates=none). Fields Google reads only (conferenceData,
// hangoutLink) stay in X-HARBOUR-GOOGLE and are not written back. Changing a series' start or recurrence at Google drops its
// changed instances, so those are left out of a write unless they differ.
package google

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"harbour/internal/contentline"
	"harbour/internal/recur"
)

// settableExtras are the X-HARBOUR-GOOGLE fields a write may carry.
var settableExtras = []string{"colorId", "guestsCanInviteOthers", "guestsCanModify", "guestsCanSeeOtherGuests"}

type localOverride struct {
	RID     time.Time
	AllDay  bool
	Payload obj
}

type localExdate struct {
	At     time.Time
	AllDay bool
}

// localSeries is a stored event ready for Google.
type localSeries struct {
	UID        string
	Master     obj
	Overrides  []localOverride
	Exdates    []localExdate
	Recurrence []string // RRULE and RDATE, as Google's strings
	ExdateText map[int64]string
	Series     bool
}

// parseLocal reads a stored object into the payloads Google takes.
func parseLocal(data []byte) (*localSeries, error) {
	root, err := contentline.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("unreadable event: %w", err)
	}
	var master *contentline.Component
	var overrides []*contentline.Component
	for _, ev := range root.Find("VEVENT") {
		if ev.Get("RECURRENCE-ID") != nil {
			overrides = append(overrides, ev)
		} else if master == nil {
			master = ev
		}
	}
	if master == nil {
		return nil, fmt.Errorf("an event without a master")
	}
	ls := &localSeries{ExdateText: map[int64]string{}}
	if l := master.Get("UID"); l != nil {
		ls.UID = l.Text()
	}
	if ls.Master, err = eventPayload(root, master); err != nil {
		return nil, err
	}
	for _, l := range master.Lines {
		switch l.Name {
		case "RRULE", "RDATE":
			ls.Series = true
			ls.Recurrence = append(ls.Recurrence, lineText(l))
		case "EXDATE":
			ts, dateOnly, _, err := recur.DateTime(l, root, time.UTC)
			if err != nil {
				continue
			}
			for _, t := range ts {
				ls.Exdates = append(ls.Exdates, localExdate{At: t, AllDay: dateOnly})
				ls.ExdateText[t.Unix()] = lineText(oneDate(l, t, dateOnly))
			}
		}
	}
	for _, ov := range overrides {
		p, err := eventPayload(root, ov)
		if err != nil {
			return nil, err
		}
		ts, dateOnly, _, err := recur.DateTime(ov.Get("RECURRENCE-ID"), root, time.UTC)
		if err != nil || len(ts) == 0 {
			continue
		}
		ls.Overrides = append(ls.Overrides, localOverride{RID: ts[0], AllDay: dateOnly, Payload: p})
	}
	return ls, nil
}

// oneDate is an EXDATE line holding a single value.
func oneDate(l *contentline.Line, t time.Time, dateOnly bool) *contentline.Line {
	n := contentline.NewLine("EXDATE", t.Format("20060102T150405"))
	if dateOnly {
		n.Value = t.Format("20060102")
		n.SetParam("VALUE", "DATE")
	} else if tz, ok := l.Param("TZID"); ok {
		n.SetParam("TZID", tz)
		n.Value = t.In(recur.Zone(tz, nil, time.UTC)).Format("20060102T150405")
	} else {
		n.Value = t.UTC().Format("20060102T150405") + "Z"
	}
	return n
}

// lineText formats a line as Google's recurrence strings are: NAME;PARAM=VALUE:value.
func lineText(l *contentline.Line) string {
	var b strings.Builder
	b.WriteString(l.Name)
	for _, p := range l.Params {
		b.WriteString(";" + p.Name + "=" + strings.Join(p.Values, ","))
	}
	return b.String() + ":" + l.Value
}

// dtPayload writes a DTSTART or DTEND value as a Google start or end.
func dtPayload(l *contentline.Line, root *contentline.Component) (obj, error) {
	ts, dateOnly, floating, err := recur.DateTime(l, root, time.UTC)
	if err != nil || len(ts) == 0 {
		return nil, fmt.Errorf("unreadable %s", l.Name)
	}
	t := ts[0]
	if dateOnly {
		return obj{"date": t.Format("2006-01-02")}, nil
	}
	tzid, has := l.Param("TZID")
	if !has || floating {
		return obj{"dateTime": t.UTC().Format("2006-01-02T15:04:05"), "timeZone": "UTC"}, nil
	}
	zone := recur.Zone(tzid, root, time.UTC)
	return obj{"dateTime": t.In(zone).Format("2006-01-02T15:04:05"), "timeZone": zone.String()}, nil
}

func extrasOf(c *contentline.Component) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for _, l := range c.All("X-HARBOUR-GOOGLE") {
		if name, ok := l.Param("X-FIELD"); ok && name != "" {
			out[name] = json.RawMessage(l.Text())
		}
	}
	return out
}

func eventPayload(root, c *contentline.Component) (obj, error) {
	p := obj{}
	text := func(n string) string {
		if l := c.Get(n); l != nil {
			return l.Text()
		}
		return ""
	}
	p["summary"], p["description"], p["location"] = text("SUMMARY"), text("DESCRIPTION"), text("LOCATION")
	ds := c.Get("DTSTART")
	if ds == nil {
		return nil, fmt.Errorf("an event without a start")
	}
	var err error
	if p["start"], err = dtPayload(ds, root); err != nil {
		return nil, err
	}
	if de := c.Get("DTEND"); de != nil {
		if p["end"], err = dtPayload(de, root); err != nil {
			return nil, err
		}
	} else {
		p["end"] = p["start"]
	}
	p["transparency"] = "opaque"
	if strings.EqualFold(text("TRANSP"), "TRANSPARENT") {
		p["transparency"] = "transparent"
	}
	p["visibility"] = "default"
	switch strings.ToUpper(text("CLASS")) {
	case "PRIVATE":
		p["visibility"] = "private"
	case "CONFIDENTIAL":
		p["visibility"] = "confidential"
	case "PUBLIC":
		p["visibility"] = "public"
	}
	p["status"] = "confirmed"
	if strings.EqualFold(text("STATUS"), "TENTATIVE") {
		p["status"] = "tentative"
	}
	extras := extrasOf(c)
	for _, f := range settableExtras {
		if raw, ok := extras[f]; ok {
			var v any
			if json.Unmarshal(raw, &v) == nil {
				p[f] = v
			}
		}
	}
	p["reminders"] = remindersPayload(c, extras)
	return p, nil
}

// remindersPayload keeps Google's reminders as they were when the alarms are what they describe, else writes the alarms.
func remindersPayload(c *contentline.Component, extras map[string]json.RawMessage) obj {
	var alarms []int
	for _, a := range c.Find("VALARM") {
		if t := a.Get("TRIGGER"); t != nil {
			if m, ok := minutesOf(t.Value); ok {
				alarms = append(alarms, m)
			}
		}
	}
	sort.Ints(alarms)
	if raw, ok := extras["reminders"]; ok {
		var rem obj
		if json.Unmarshal(raw, &rem) == nil {
			var have []int
			for _, o := range asList(rem["overrides"]) {
				if m, ok := o.(map[string]any); ok && str(m["method"]) == "popup" {
					have = append(have, intOf(m["minutes"]))
				}
			}
			sort.Ints(have)
			if reflect.DeepEqual(have, alarms) || (len(have) == 0 && len(alarms) == 0) {
				return rem
			}
		}
	}
	over := []any{}
	for _, m := range alarms {
		over = append(over, obj{"method": "popup", "minutes": m})
	}
	return obj{"useDefault": false, "overrides": over}
}

// minutesOf reads "-PT15M", "-PT1H" or "-P1D" from a trigger as minutes before the start.
func minutesOf(trigger string) (int, bool) {
	t := strings.TrimPrefix(strings.TrimSpace(trigger), "-")
	if t == trigger || !strings.HasPrefix(t, "P") {
		return 0, false
	}
	total, num := 0, ""
	for _, c := range strings.TrimPrefix(t, "P") {
		switch {
		case c >= '0' && c <= '9':
			num += string(c)
		case c == 'T':
		default:
			n, _ := strconv.Atoi(num)
			num = ""
			switch c {
			case 'W':
				total += n * 7 * 24 * 60
			case 'D':
				total += n * 24 * 60
			case 'H':
				total += n * 60
			case 'M':
				total += n
			case 'S':
			default:
				return 0, false
			}
		}
	}
	return total, true
}

// diff returns the fields of local that differ from what Google holds. Times compare as instants, missing text as empty, and
// the defaults of transparency, visibility and status as Google would have them.
func diff(local, remote obj) obj {
	out := obj{}
	for k, v := range local {
		rv := remote[k]
		switch k {
		case "start", "end":
			if sameTime(sub(local, k), sub(remote, k)) {
				continue
			}
		case "summary", "description", "location":
			if str(v) == str(rv) {
				continue
			}
		case "transparency":
			if str(v) == orStr(str(rv), "opaque") {
				continue
			}
		case "visibility":
			if str(v) == orStr(str(rv), "default") {
				continue
			}
		case "status":
			if str(v) == orStr(str(rv), "confirmed") {
				continue
			}
		default:
			if jsonEqual(v, rv) {
				continue
			}
		}
		out[k] = v
	}
	return out
}

func orStr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func sameTime(a, b obj) bool {
	ta, _, da, oka := gtime(a)
	tb, _, db, okb := gtime(b)
	return oka && okb && da == db && ta.Equal(tb)
}

func jsonEqual(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}
