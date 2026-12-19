// @file clientzone_test.go
// @description ForClient hands out times in zones a client can read: Outlook's "Customized Time Zone" becomes the IANA zone with the same rules, a fixed-offset VTIMEZONE becomes UTC, and the stored TZID survives a write that does not change the time.
package ical

import (
	"strings"
	"testing"

	"harbour/internal/contentline"
)

// outlookInvite is an event as Outlook sends it in an invitation: its zone is a VTIMEZONE named "Customized Time Zone".
func outlookInvite(standard, daylight string) string {
	vtz := "BEGIN:VTIMEZONE\nTZID:Customized Time Zone\n" + standard + daylight + "END:VTIMEZONE\n"
	return "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:Microsoft Exchange Server 2010\n" + vtz +
		"BEGIN:VEVENT\nUID:outlook-1\nDTSTAMP:20261103T080000Z\nSUMMARY:Budget review\n" +
		"DTSTART;TZID=Customized Time Zone:20261216T140000\nDTEND;TZID=Customized Time Zone:20261216T150000\n" +
		"EXDATE;TZID=Customized Time Zone:20261223T140000\nRRULE:FREQ=WEEKLY\nEND:VEVENT\nEND:VCALENDAR\n"
}

const (
	cetStandard = "BEGIN:STANDARD\nDTSTART:16010101T030000\nTZOFFSETFROM:+0200\nTZOFFSETTO:+0100\nRRULE:FREQ=YEARLY;INTERVAL=1;BYDAY=-1SU;BYMONTH=10\nEND:STANDARD\n"
	cetDaylight = "BEGIN:DAYLIGHT\nDTSTART:16010101T020000\nTZOFFSETFROM:+0100\nTZOFFSETTO:+0200\nRRULE:FREQ=YEARLY;INTERVAL=1;BYDAY=-1SU;BYMONTH=3\nEND:DAYLIGHT\n"
	usStandard  = "BEGIN:STANDARD\nDTSTART:16010101T020000\nTZOFFSETFROM:-0400\nTZOFFSETTO:-0500\nRRULE:FREQ=YEARLY;BYDAY=1SU;BYMONTH=11\nEND:STANDARD\n"
	usDaylight  = "BEGIN:DAYLIGHT\nDTSTART:16010101T020000\nTZOFFSETFROM:-0500\nTZOFFSETTO:-0400\nRRULE:FREQ=YEARLY;BYDAY=2SU;BYMONTH=3\nEND:DAYLIGHT\n"
	fixedOnly   = "BEGIN:STANDARD\nDTSTART:16010101T000000\nTZOFFSETFROM:+0530\nTZOFFSETTO:+0530\nEND:STANDARD\n"
)

func TestForClientNamesACustomZoneByItsIANAZone(t *testing.T) {
	for _, tc := range []struct{ name, vtz, want string }{
		{"the household's own rules", cetStandard + cetDaylight, "Europe/Amsterdam"},
		{"another zone's rules", usStandard + usDaylight, "America/New_York"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			master := served(t, parse(t, outlookInvite(tc.vtz, "")))
			if master.Start == nil || *master.Start != (DateTime{DateTime: "2026-12-16T14:00:00", TZID: tc.want}) {
				t.Errorf("start = %+v, want 14:00 in %s", master.Start, tc.want)
			}
			if master.End == nil || master.End.TZID != tc.want || len(master.ExDates) != 1 || master.ExDates[0].TZID != tc.want {
				t.Errorf("end = %+v, exdates = %+v, want %s", master.End, master.ExDates, tc.want)
			}
		})
	}
}

func TestForClientGivesAFixedOffsetZoneAsUTC(t *testing.T) {
	master := served(t, parse(t, outlookInvite(fixedOnly, "")))
	if master.Start == nil || *master.Start != (DateTime{DateTime: "2026-12-16T08:30:00Z"}) {
		t.Errorf("start = %+v, want 08:30 UTC (14:00 at +05:30)", master.Start)
	}
}

func TestACustomZoneSurvivesAWriteThatKeepsTheTime(t *testing.T) {
	root := parse(t, outlookInvite(cetStandard, cetDaylight))
	master := served(t, root)
	// The panel sends back the times it was given (with the IANA name) beside a new title: the times are no change.
	changes := map[string]Change{"summary": change("Budget review", "Budget review Q4"), "start": change(master.Start, master.Start)}
	if conflicts, err := Apply(root, ScopeSeries, "", changes, ams); err != nil || len(conflicts) != 0 {
		t.Fatalf("conflicts = %v, err = %v", conflicts, err)
	}
	if got := dtstart(root); !strings.Contains(got, "TZID=Customized Time Zone:20261216T140000") {
		t.Errorf("DTSTART = %q, want the stored TZID kept", got)
	}
	// A new time is written with the IANA name, at the wall clock the person chose.
	moved := DateTime{DateTime: "2026-12-16T15:00:00", TZID: "Europe/Amsterdam"}
	if _, err := Apply(root, ScopeSeries, "", map[string]Change{"start": change(master.Start, moved)}, ams); err != nil {
		t.Fatal(err)
	}
	if got := dtstart(root); !strings.Contains(got, "TZID=Europe/Amsterdam:20261216T150000") {
		t.Errorf("DTSTART = %q, want 15:00 Europe/Amsterdam", got)
	}
}

// served is the master as the app is handed it.
func served(t *testing.T, root *contentline.Component) Event {
	t.Helper()
	master, _, err := Read(root, ams)
	if err != nil {
		t.Fatal(err)
	}
	return ForClient(master, root, ams)
}

// dtstart is the event's DTSTART line as written.
func dtstart(root *contentline.Component) string {
	for _, line := range strings.Split(string(root.Bytes()), "\r\n") {
		if strings.HasPrefix(line, "DTSTART;") {
			return line
		}
	}
	return ""
}
