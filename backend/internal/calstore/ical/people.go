// @file people.go
// @description Reminders, attendees and the organizer of an event: how their lines are edited in place (a pure move out of apply.go).
// Used by: Apply (apply.go).
package ical

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"harbour/internal/contentline"
)

func triggerLine(a *contentline.Component, r Reminder) error {
	l := a.Get("TRIGGER")
	if l == nil {
		l = contentline.NewLine("TRIGGER", "")
		a.Add(l)
	}
	tr := strings.TrimSpace(r.Trigger)
	if strings.HasPrefix(tr, "-") || strings.HasPrefix(tr, "+") || strings.HasPrefix(tr, "P") {
		if _, _, _, ok := parseDur(tr); !ok {
			return fmt.Errorf("bad reminder trigger %q", r.Trigger)
		}
		l.Value = tr
		l.SetParam("VALUE")
		if strings.EqualFold(r.Related, "end") {
			l.SetParam("RELATED", "END")
		} else {
			l.SetParam("RELATED")
		}
		return nil
	}
	t, err := time.Parse(time.RFC3339, tr)
	if err != nil {
		return fmt.Errorf("bad reminder trigger %q", r.Trigger)
	}
	l.Value = t.UTC().Format("20060102T150405Z")
	l.SetParam("VALUE", "DATE-TIME")
	l.SetParam("RELATED")
	return nil
}

func setReminders(t *target, to json.RawMessage) error {
	var want []Reminder
	if err := decode(to, &want); err != nil {
		return err
	}
	byID := map[string]Reminder{}
	for _, r := range want {
		if r.ID != "" {
			byID[r.ID] = r
		}
	}
	seen := map[string]bool{}
	n := 0
	for _, a := range t.comp.Find("VALARM") {
		if !modelledAlarm(a) {
			continue
		}
		id := alarmID(a, n)
		n++
		r, ok := byID[id]
		if !ok {
			t.comp.RemoveChild(a)
			continue
		}
		seen[id] = true
		cur := readAlarm(a, id)
		if cur.Trigger != r.Trigger || (r.Related != "" && cur.Related != r.Related) {
			if err := triggerLine(a, r); err != nil {
				return err
			}
		}
	}
	for _, r := range want {
		if r.ID != "" && seen[r.ID] {
			continue
		}
		id := r.ID
		if id == "" || strings.HasPrefix(id, "#") {
			id = NewUUID()
		}
		a := contentline.NewComponent("VALARM")
		a.Add(contentline.NewLine("ACTION", "DISPLAY"))
		a.Add(contentline.NewTextLine("DESCRIPTION", "Reminder"))
		if err := triggerLine(a, r); err != nil {
			return err
		}
		a.Add(contentline.NewLine("UID", id))
		t.comp.AddChild(a)
	}
	return nil
}

func personLine(name string, p Person) (*contentline.Line, error) {
	if strings.TrimSpace(p.Email) == "" {
		return nil, fmt.Errorf("a person needs an email address")
	}
	l := contentline.NewLine(name, "mailto:"+strings.TrimSpace(p.Email))
	editPerson(l, p)
	return l, nil
}

func editPerson(l *contentline.Line, p Person) {
	set := func(param, v string) {
		if v == "" {
			l.SetParam(param)
		} else {
			l.SetParam(param, v)
		}
	}
	set("CN", p.Name)
	set("PARTSTAT", strings.ToUpper(p.Partstat))
	set("ROLE", strings.ToUpper(p.Role))
}

func setAttendees(t *target, to json.RawMessage) error {
	var want []Person
	if err := decode(to, &want); err != nil {
		return err
	}
	byEmail := map[string]Person{}
	for _, p := range want {
		byEmail[strings.ToLower(strings.TrimSpace(p.Email))] = p
	}
	seen := map[string]bool{}
	t.comp.Remove(func(l *contentline.Line) bool {
		if l.Name != "ATTENDEE" {
			return false
		}
		cur := readPerson(l)
		key := strings.ToLower(cur.Email)
		p, ok := byEmail[key]
		if !ok {
			return true
		}
		seen[key] = true
		if cur != (Person{Email: cur.Email, Name: p.Name, Partstat: strings.ToLower(p.Partstat), Role: strings.ToLower(p.Role)}) {
			editPerson(l, p)
		}
		return false
	})
	for _, p := range want {
		if seen[strings.ToLower(strings.TrimSpace(p.Email))] {
			continue
		}
		l, err := personLine("ATTENDEE", p)
		if err != nil {
			return err
		}
		t.comp.Add(l)
	}
	return nil
}

func setOrganizer(t *target, to json.RawMessage) error {
	var p *Person
	if err := decode(to, &p); err != nil {
		return err
	}
	if p == nil || p.Email == "" {
		setRaw(t.comp, "ORGANIZER", "")
		return nil
	}
	if l := t.comp.Get("ORGANIZER"); l != nil {
		l.Value = "mailto:" + strings.TrimSpace(p.Email)
		editPerson(l, *p)
		return nil
	}
	l, err := personLine("ORGANIZER", *p)
	if err != nil {
		return err
	}
	t.comp.Add(l)
	return nil
}
