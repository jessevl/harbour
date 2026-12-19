// @file alarm.go
// @description The default reminder of a calendar over DAV: CALDAV:default-alarm-vevent-datetime and CALDAV:default-alarm-vevent-date (the CalDAV default alarm properties that Apple's clients read and write: the VALARM a client adds to a new event with a time, or an all-day one) are read from, and written to, the collection's `alarmTimed` and `alarmDay`. Only the people who may change the calendar may set them; a value that is not a plain relative reminder answers 403 and the calendar keeps what it had.
// Used by: props.go (reading), proppatch.go (writing).
//
// The property is not part of allprop; a client asks for it by name. An empty value says the calendar has no default.
package dav

import (
	"fmt"
	"strings"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/dav/davxml"
	"harbour/internal/household"
)

var (
	cAlarmTimed = davxml.C("default-alarm-vevent-datetime")
	cAlarmDay   = davxml.C("default-alarm-vevent-date")
)

// alarmText is the VALARM a trigger stands for, in iCalendar text, or "" for no default.
func alarmText(trigger string) string {
	if trigger == "" {
		return ""
	}
	return "BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:Reminder\r\nTRIGGER:" + trigger + "\r\nEND:VALARM\r\n"
}

// alarmTrigger reads the trigger of a VALARM a client sent: empty text is no default; otherwise one DISPLAY or AUDIO alarm with a duration related to the start.
func alarmTrigger(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil
	}
	c, err := contentline.Parse([]byte(text + "\r\n"))
	if err != nil || c.Name != "VALARM" {
		return "", fmt.Errorf("not a VALARM")
	}
	tr := c.Get("TRIGGER")
	if tr == nil {
		return "", fmt.Errorf("no TRIGGER")
	}
	if rel, ok := tr.Param("RELATED"); ok && strings.EqualFold(rel, "END") {
		return "", fmt.Errorf("a default reminder is related to the start")
	}
	if vt, _ := tr.Param("VALUE"); vt != "" && !strings.EqualFold(vt, "DURATION") {
		return "", fmt.Errorf("a default reminder is a duration")
	}
	v := strings.TrimSpace(tr.Value)
	if v == "PT0S" || v == "-PT0S" || v == "+PT0S" {
		v = "PT0S"
	}
	if v == "" || !calstore.ValidAlarm(v) {
		return "", fmt.Errorf("unsupported trigger %q", tr.Value)
	}
	return v, nil
}

// canManageCollection says whether the viewer may change the calendar's own settings: its owner, or an adult for the family space.
func (q *rq) canManageCollection(cv *collView) bool {
	c := cv.Collection
	if c.Owner != "" {
		return c.Owner == q.v.User
	}
	return q.v.Role == household.RoleAdult
}

// saveAlarms writes the default reminders a PROPPATCH set to the collection, so the web app applies them as well.
func (q *rq) saveAlarms(cv *collView, alarms map[davxml.Name]string) error {
	if len(alarms) == 0 {
		return nil
	}
	var patch calstore.CollectionPatch
	if v, ok := alarms[cAlarmTimed]; ok {
		patch.AlarmTimed = &v
	}
	if v, ok := alarms[cAlarmDay]; ok {
		patch.AlarmDay = &v
	}
	c, err := q.s.store.UpdateCollection(q.ctx, cv.Collection.ID, patch)
	if err != nil {
		return err
	}
	cv.Collection = *c
	return nil
}
