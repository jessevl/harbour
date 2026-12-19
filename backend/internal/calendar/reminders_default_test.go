// @file reminders_default_test.go
// @description The default reminder of a calendar: saved on the calendar and refused when malformed, written as a VALARM into a new web event (a timed one and an all-day one), not added when the panel sends reminders of its own, "None" included, and an alarm another client wrote survives an edit of the reminders.
// Used by: go test.
package calendar_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestDefaultReminderAppliesToNewEvents(t *testing.T) {
	w := newWorld(t)
	c := w.collection("jelle", "personal")
	url := "/api/calendar/collections/" + c.ID
	if code := w.call("jelle", "PATCH", url, `{"alarmTimed": "soon"}`, nil); code != 400 {
		t.Fatalf("bad trigger: %d", code)
	}
	var got struct{ AlarmTimed, AlarmDay string }
	if code := w.call("jelle", "PATCH", url, `{"alarmTimed": "-PT15M", "alarmDay": "-PT15H"}`, &got); code != 200 || got.AlarmTimed != "-PT15M" || got.AlarmDay != "-PT15H" {
		t.Fatalf("patch: %d %+v", code, got)
	}
	if code := w.call("mila", "PATCH", url, `{"alarmTimed": ""}`, nil); code != 403 {
		t.Fatalf("someone else's calendar: %d", code)
	}
	create := func(event string) obj {
		var out struct{ Object obj }
		body := fmt.Sprintf(`{"collection": %q, "event": %s}`, c.ID, event)
		code := w.call("jelle", "POST", "/api/calendar/events", body, &out)
		if code != 201 {
			t.Fatalf("create: %d", code)
		}
		return out.Object
	}
	timed := create(`{"summary": "Dentist", "start": {"dateTime": "2026-11-20T09:00:00", "tzid": "Europe/Amsterdam"}}`)
	if s := w.storedText(timed.ID); !strings.Contains(s, "BEGIN:VALARM") || !strings.Contains(s, "TRIGGER:-PT15M") {
		t.Errorf("timed event has no default alarm:\n%s", s)
	}
	allDay := create(`{"summary": "Holiday", "start": {"date": "2026-11-21"}}`)
	if s := w.storedText(allDay.ID); !strings.Contains(s, "TRIGGER:-PT15H") {
		t.Errorf("all-day event has no default alarm:\n%s", s)
	}
	none := create(`{"summary": "Quiet", "start": {"dateTime": "2026-11-20T11:00:00", "tzid": "Europe/Amsterdam"}, "reminders": []}`)
	if s := w.storedText(none.ID); strings.Contains(s, "VALARM") {
		t.Errorf("an explicit None got an alarm:\n%s", s)
	}
	own := create(`{"summary": "Own", "start": {"dateTime": "2026-11-20T12:00:00", "tzid": "Europe/Amsterdam"}, "reminders": [{"trigger": "-PT1H", "related": "start"}]}`)
	if s := w.storedText(own.ID); strings.Contains(s, "-PT15M") || !strings.Contains(s, "TRIGGER:-PT1H") {
		t.Errorf("own reminder:\n%s", s)
	}
}

func TestEditingRemindersKeepsOtherClientsAlarms(t *testing.T) {
	w := newWorld(t)
	c := w.collection("jelle", "personal")
	text := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//x//EN\r\nBEGIN:VEVENT\r\nUID:alarm-keep\r\nDTSTAMP:20261101T080000Z\r\nDTSTART:20261120T090000Z\r\nDTEND:20261120T100000Z\r\nSUMMARY:Keep\r\n" +
		"BEGIN:VALARM\r\nACTION:EMAIL\r\nTRIGGER:-PT1H\r\nATTENDEE:mailto:a@example.org\r\nSUMMARY:mail me\r\nDESCRIPTION:d\r\nEND:VALARM\r\n" +
		"BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:x\r\nTRIGGER:-PT10M\r\nUID:phone-1\r\nX-WR-ALARMUID:phone-1\r\nEND:VALARM\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	o := w.put(c.ID, "alarm-keep.ics", text)
	var out patchAnswer
	body := `{"scope": "series", "changes": {"reminders": {"from": [], "to": [{"id": "phone-1", "trigger": "-PT30M", "related": "start"}, {"id": "", "trigger": "-P1D", "related": "start"}]}}}`
	if code := w.call("jelle", "PATCH", "/api/calendar/events/"+o.ID, body, &out); code != 200 {
		t.Fatalf("patch: %d", code)
	}
	s := w.storedText(o.ID)
	for _, want := range []string{"ACTION:EMAIL", "ATTENDEE:mailto:a@example.org", "TRIGGER:-PT30M", "TRIGGER:-P1D"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s:\n%s", want, s)
		}
	}
	if strings.Contains(s, "TRIGGER:-PT10M") {
		t.Errorf("the changed alarm kept its old trigger:\n%s", s)
	}
	if out.Object.ETag == o.ETag {
		t.Error("the ETag did not change")
	}
}
