package mail

import (
	"strings"
	"testing"

	"harbour/internal/mailsrc"
)

// A calendar file counts by its type or, for a generic type, by its .ics name.
func TestCalendarFileByTypeOrName(t *testing.T) {
	for _, c := range []struct {
		typ, name string
		want      bool
	}{
		{"text/calendar", "", true}, {"text/calendar; method=REQUEST", "x", true},
		{"application/octet-stream", "Season.ICS", true}, {"text/plain", "season.ics", true},
		{"application/octet-stream", "season.pdf", false}, {"text/plain", "", false}, {"application/pdf", "a.ics", false},
	} {
		if got := mailsrc.IsCalendarFile(c.typ, c.name); got != c.want {
			t.Errorf("IsCalendarFile(%q, %q) = %v", c.typ, c.name, got)
		}
	}
}

func TestCalendarPartReadsAnOctetStreamIcsFile(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:a@x\r\nDTSTART:20261201T100000Z\r\nSUMMARY:Match\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	raw := "From: club@example.org\r\nSubject: Season\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nSee the file.\r\n" +
		"--b\r\nContent-Type: application/octet-stream; name=\"season.ics\"\r\nContent-Disposition: attachment; filename=\"season.ics\"\r\n\r\n" + ics +
		"--b--\r\n"
	got := calendarPart([]byte(raw))
	if got == nil || !strings.Contains(string(got), "UID:a@x") {
		t.Fatalf("calendarPart = %q", got)
	}
	if calendarPart([]byte(strings.ReplaceAll(raw, "season.ics", "season.txt"))) != nil {
		t.Error("a part named .txt was read as a calendar")
	}
}
