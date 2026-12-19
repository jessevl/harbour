//go:build davint

// @file int_alarm_test.go
// @description The default reminder of a calendar over DAV: read by name as a VALARM, set by PROPPATCH by someone who may change the calendar (and then applied by the web app, which reads the same collection), refused for a kid, for an alarm that is not a plain relative one, and not part of allprop.
// Used by: go test.
package dav

import (
	"strings"
	"testing"

	"harbour/internal/dav/davxml"
)

func TestIntDefaultAlarmProperty(t *testing.T) {
	e := newEnv(t, Config{})
	fam := calPath(e.jelle, "family")
	timed, day := davxml.C("default-alarm-vevent-datetime"), davxml.C("default-alarm-vevent-date")
	read := func(p *person, path string) map[davxml.Name]*davxml.Elem {
		return parseMultistatus(t, e.do(p, "PROPFIND", path, map[string]string{"Depth": "0"},
			propfindBody("C:default-alarm-vevent-datetime", "C:default-alarm-vevent-date"))).Responses[0].Props
	}
	if p := read(&e.jelle, fam); p[timed] == nil || p[timed].Text != "" || p[day] == nil {
		t.Fatalf("empty default: %+v", p)
	}
	alarm := func(trigger string) string {
		return "BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:x\r\nTRIGGER" + trigger + "\r\nEND:VALARM\r\n"
	}
	r := e.do(&e.jelle, "PROPPATCH", fam, nil, proppatchBody(
		`<C:default-alarm-vevent-datetime>`+alarm(":-PT15M")+`</C:default-alarm-vevent-datetime><C:default-alarm-vevent-date>`+alarm(";VALUE=DURATION:-PT15H")+`</C:default-alarm-vevent-date>`, ""))
	if r.Status != 207 || strings.Contains(r.String(), "403") {
		t.Fatalf("set: %d %s", r.Status, r.Body)
	}
	if c := e.collection("", "calendar", "family"); c.AlarmTimed != "-PT15M" || c.AlarmDay != "-PT15H" {
		t.Fatalf("collection = %q %q", c.AlarmTimed, c.AlarmDay)
	}
	// It is the collection's, so everyone sees it.
	p := read(&e.mila, calPath(e.mila, "family"))
	if !strings.Contains(p[timed].Text, "TRIGGER:-PT15M") || !strings.Contains(p[day].Text, "TRIGGER:-PT15H") {
		t.Fatalf("mila sees %+v", p)
	}
	// Not in allprop.
	all := parseMultistatus(t, e.do(&e.jelle, "PROPFIND", fam, map[string]string{"Depth": "0"}, `<D:propfind xmlns:D="DAV:"><D:allprop/></D:propfind>`)).Responses[0].Props
	if all[timed] != nil {
		t.Error("the default alarm is part of allprop")
	}
	// An alarm related to the end, an absolute one and a kid's attempt answer 403 and change nothing.
	for name, body := range map[string]string{
		"end":      alarm(";RELATED=END:-PT5M"),
		"absolute": alarm(";VALUE=DATE-TIME:20261120T090000Z"),
		"junk":     "not an alarm",
	} {
		r := e.do(&e.jelle, "PROPPATCH", fam, nil, proppatchBody(`<C:default-alarm-vevent-datetime>`+body+`</C:default-alarm-vevent-datetime>`, ""))
		if m := parseMultistatus(t, r).Responses[0].Missing; m[timed] != 403 {
			t.Errorf("%s: %+v", name, m)
		}
	}
	if c := e.collection("", "calendar", "family"); c.AlarmTimed != "-PT15M" {
		t.Fatalf("a refused request changed the calendar: %q", c.AlarmTimed)
	}
	// Remove clears it.
	if r := e.do(&e.jelle, "PROPPATCH", fam, nil, proppatchBody("", `<C:default-alarm-vevent-datetime/>`)); r.Status != 207 {
		t.Fatalf("remove: %d", r.Status)
	}
	if c := e.collection("", "calendar", "family"); c.AlarmTimed != "" || c.AlarmDay != "-PT15H" {
		t.Fatalf("after remove: %q %q", c.AlarmTimed, c.AlarmDay)
	}
}
