// @file recur_test.go
// @description Unit tests for Resolve, Zone, DateTime, Span and the limits of Expand.
// Used by: go test.
package recur

import (
	"strings"
	"testing"
	"time"

	"harbour/internal/contentline"
)

func loc(t testing.TB, name string) *time.Location {
	t.Helper()
	l, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func ics(t testing.TB, body string) *contentline.Component {
	t.Helper()
	s := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//test//EN\r\n" + strings.ReplaceAll(body, "\n", "\r\n") + "\r\nEND:VCALENDAR\r\n"
	root, err := contentline.Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestResolve(t *testing.T) {
	cases := []struct {
		zone        string
		y, mo, d    int
		h, mi       int
		want        string
		wantIsFirst bool
	}{
		{"America/New_York", 2026, 3, 8, 2, 30, "2026-03-08T03:30:00-04:00", false}, // gap: offset before it
		{"Europe/Amsterdam", 2026, 3, 29, 2, 30, "2026-03-29T03:30:00+02:00", false},
		{"Europe/Amsterdam", 2026, 10, 25, 2, 30, "2026-10-25T02:30:00+02:00", true}, // overlap: first occurrence
		{"America/New_York", 2026, 11, 1, 1, 30, "2026-11-01T01:30:00-04:00", true},
		{"Australia/Sydney", 2026, 4, 5, 2, 30, "2026-04-05T02:30:00+11:00", true},
		{"Australia/Sydney", 2026, 10, 4, 2, 30, "2026-10-04T03:30:00+11:00", false},
		{"Europe/Amsterdam", 2026, 7, 1, 12, 0, "2026-07-01T12:00:00+02:00", false},
	}
	for _, c := range cases {
		got := Resolve(c.y, time.Month(c.mo), c.d, c.h, c.mi, 0, loc(t, c.zone))
		if got.Format(time.RFC3339) != c.want {
			t.Errorf("%s %d-%02d-%02d %02d:%02d: got %s, want %s", c.zone, c.y, c.mo, c.d, c.h, c.mi, got.Format(time.RFC3339), c.want)
		}
	}
	if got := Resolve(2026, 1, 1, 0, 0, 0, nil); got.Location() != time.UTC {
		t.Errorf("nil zone: %v", got)
	}
}

func TestZone(t *testing.T) {
	ams := loc(t, "Europe/Amsterdam")
	if z := Zone("America/New_York", nil, ams); z.String() != "America/New_York" {
		t.Errorf("IANA: %v", z)
	}
	if z := Zone("W. Europe Standard Time", nil, time.UTC); z.String() != "Europe/Berlin" {
		t.Errorf("Windows: %v", z)
	}
	if z := Zone("/mozilla.org/20070129_1/Europe/Amsterdam", nil, time.UTC); z.String() != "Europe/Amsterdam" {
		t.Errorf("path: %v", z)
	}
	if z := Zone("Nowhere Standard Time", nil, ams); z != ams {
		t.Errorf("unknown should be display: %v", z)
	}
	if z := Zone("", nil, nil); z != time.UTC {
		t.Errorf("nil display: %v", z)
	}

	root := ics(t, `BEGIN:VTIMEZONE
TZID:Customized Time Zone
BEGIN:STANDARD
DTSTART:16010101T030000
TZOFFSETFROM:+0200
TZOFFSETTO:+0100
RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10
END:STANDARD
BEGIN:DAYLIGHT
DTSTART:16010101T020000
TZOFFSETFROM:+0100
TZOFFSETTO:+0200
RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=3
END:DAYLIGHT
END:VTIMEZONE
BEGIN:VTIMEZONE
TZID:US Custom
BEGIN:STANDARD
DTSTART:16010101T020000
TZOFFSETFROM:-0400
TZOFFSETTO:-0500
RRULE:FREQ=YEARLY;BYDAY=1SU;BYMONTH=11
END:STANDARD
BEGIN:DAYLIGHT
DTSTART:16010101T020000
TZOFFSETFROM:-0500
TZOFFSETTO:-0400
RRULE:FREQ=YEARLY;BYDAY=2SU;BYMONTH=3
END:DAYLIGHT
END:VTIMEZONE
BEGIN:VTIMEZONE
TZID:Fixed
BEGIN:STANDARD
DTSTART:16010101T000000
TZOFFSETFROM:+0530
TZOFFSETTO:+0530
END:STANDARD
END:VTIMEZONE`)
	if z := Zone("Customized Time Zone", root, time.UTC); z.String() != "Europe/Amsterdam" {
		t.Errorf("EU VTIMEZONE: %v", z)
	}
	if z := Zone("US Custom", root, time.UTC); z.String() != "America/New_York" {
		t.Errorf("US VTIMEZONE: %v", z)
	}
	z := Zone("Fixed", root, ams)
	if off := offsetAt(z, time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC).Unix()); off != 5*3600+1800 {
		t.Errorf("fixed offset: %d", off)
	}
}

func TestDateTime(t *testing.T) {
	ams := loc(t, "Europe/Amsterdam")
	root := ics(t, "BEGIN:VEVENT\nUID:x\nEXDATE;TZID=Europe/Amsterdam:20261021T164500,20261028T164500\nEXDATE;VALUE=DATE:20261021,20261022\nDTSTART:20261023T090000\nRDATE;VALUE=PERIOD:20261101T100000Z/PT1H\nEND:VEVENT")
	ev := root.Find("VEVENT")[0]
	ts, dateOnly, floating, err := DateTime(ev.Get("EXDATE"), root, time.UTC)
	if err != nil || len(ts) != 2 || dateOnly || floating {
		t.Fatalf("list: %v %v %v %v", ts, dateOnly, floating, err)
	}
	if ts[1].Format(time.RFC3339) != "2026-10-28T16:45:00+01:00" || ts[1].Location().String() != ams.String() {
		t.Errorf("second: %v", ts[1])
	}
	ts, dateOnly, _, err = DateTime(ev.All("EXDATE")[1], root, ams)
	if err != nil || len(ts) != 2 || !dateOnly || ts[1].Format("2006-01-02") != "2026-10-22" {
		t.Errorf("dates: %v %v %v", ts, dateOnly, err)
	}
	ts, dateOnly, floating, err = DateTime(ev.Get("DTSTART"), root, ams)
	if err != nil || !floating || dateOnly || ts[0].Location().String() != ams.String() {
		t.Errorf("floating: %v %v %v %v", ts, dateOnly, floating, err)
	}
	ts, _, _, err = DateTime(ev.Get("RDATE"), root, ams)
	if err != nil || ts[0].Location() != time.UTC || ts[0].Hour() != 10 {
		t.Errorf("period: %v %v", ts, err)
	}
	for _, bad := range []string{"20261301", "20261023T250000", "2026-10-23", "20260230", "", "20261023T0900"} {
		l := contentline.NewLine("DTSTART", bad)
		if _, _, _, err := DateTime(l, nil, ams); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}

func TestParseDuration(t *testing.T) {
	ok := map[string]time.Duration{
		"PT15M": 15 * time.Minute, "P1D": 24 * time.Hour, "P1W": 7 * 24 * time.Hour, "P1DT2H30M": 26*time.Hour + 30*time.Minute,
		"-PT5M": -5 * time.Minute, "PT0S": 0,
	}
	for in, want := range ok {
		if got, good := parseDuration(in); !good || got != want {
			t.Errorf("%s: %v %v", in, got, good)
		}
	}
	for _, in := range []string{"", "P", "PT", "15M", "P1H", "PT1D", "P1DT"} {
		if _, good := parseDuration(in); good {
			t.Errorf("%q should fail", in)
		}
	}
}

func TestSpan(t *testing.T) {
	ams := loc(t, "Europe/Amsterdam")
	check := func(name, body, wantStart, wantEnd string, wantRecurs bool) {
		t.Helper()
		s, e, recurs, err := Span(ics(t, body), ams)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		if s.Format(time.RFC3339) != wantStart || (wantEnd != "unbounded" && e.Format(time.RFC3339) != wantEnd) || (wantEnd == "unbounded" && !e.Equal(Unbounded)) || recurs != wantRecurs {
			t.Errorf("%s: got %s - %s recurs %v", name, s.Format(time.RFC3339), e.Format(time.RFC3339), recurs)
		}
	}
	check("single", "BEGIN:VEVENT\nUID:a\nDTSTART;TZID=Europe/Amsterdam:20261023T090000\nDTEND;TZID=Europe/Amsterdam:20261023T100000\nEND:VEVENT",
		"2026-10-23T09:00:00+02:00", "2026-10-23T10:00:00+02:00", false)
	check("endless", "BEGIN:VEVENT\nUID:a\nDTSTART;TZID=Europe/Amsterdam:20261023T090000\nDURATION:PT1H\nRRULE:FREQ=WEEKLY\nEND:VEVENT",
		"2026-10-23T09:00:00+02:00", "unbounded", true)
	check("count", "BEGIN:VEVENT\nUID:a\nDTSTART;TZID=Europe/Amsterdam:20261023T090000\nDURATION:PT1H\nRRULE:FREQ=WEEKLY;COUNT=3\nEND:VEVENT",
		"2026-10-23T09:00:00+02:00", "2026-11-06T10:00:00+01:00", true)
	check("until", "BEGIN:VEVENT\nUID:a\nDTSTART;VALUE=DATE:20261023\nRRULE:FREQ=DAILY;UNTIL=20261026\nEND:VEVENT",
		"2026-10-23T00:00:00+02:00", "2026-10-27T00:00:00+01:00", true)
	check("rdate widens", "BEGIN:VEVENT\nUID:a\nDTSTART;TZID=Europe/Amsterdam:20261023T090000\nDURATION:PT1H\nRDATE;TZID=Europe/Amsterdam:20261230T090000\nEND:VEVENT",
		"2026-10-23T09:00:00+02:00", "2026-12-30T10:00:00+01:00", true)
	check("override moved out widens", "BEGIN:VEVENT\nUID:a\nDTSTART;TZID=Europe/Amsterdam:20261023T090000\nDURATION:PT1H\nRRULE:FREQ=WEEKLY;COUNT=2\nEND:VEVENT\n"+
		"BEGIN:VEVENT\nUID:a\nRECURRENCE-ID;TZID=Europe/Amsterdam:20261030T090000\nDTSTART;TZID=Europe/Amsterdam:20270101T090000\nDURATION:PT1H\nEND:VEVENT",
		"2026-10-23T09:00:00+02:00", "2027-01-01T10:00:00+01:00", true)
	check("rule with no match", "BEGIN:VEVENT\nUID:a\nDTSTART;TZID=Europe/Amsterdam:20260201T090000\nDURATION:PT1H\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=31;COUNT=5\nEND:VEVENT",
		"2026-02-01T09:00:00+01:00", "2026-02-01T10:00:00+01:00", true)
	if _, _, _, err := Span(ics(t, "BEGIN:VTODO\nUID:a\nEND:VTODO"), ams); err == nil {
		t.Error("no VEVENT should fail")
	}
	if _, _, _, err := Span(ics(t, "BEGIN:VEVENT\nUID:a\nDTSTART:garbage\nEND:VEVENT"), ams); err == nil {
		t.Error("bad DTSTART should fail")
	}
}

func TestLimits(t *testing.T) {
	ams := loc(t, "Europe/Amsterdam")
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, ams)
	to := time.Date(2027, 1, 1, 0, 0, 0, 0, ams)

	// A rule that never matches ends at once.
	root := ics(t, "BEGIN:VEVENT\nUID:a\nDTSTART;TZID=Europe/Amsterdam:20260201T090000\nDURATION:PT1H\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=31\nEND:VEVENT")
	got, err := Expand(root, Options{From: from, To: to, Display: ams})
	if err != nil || len(got) != 1 {
		t.Errorf("never matching: %d %v", len(got), err)
	}

	// SECONDLY over a year stops at MaxInstances and at the candidate cap.
	root = ics(t, "BEGIN:VEVENT\nUID:a\nDTSTART;TZID=Europe/Amsterdam:20260101T000000\nDURATION:PT1S\nRRULE:FREQ=SECONDLY\nEND:VEVENT")
	got, err = Expand(root, Options{From: from, To: to, Display: ams, MaxInstances: 50})
	if err != nil || len(got) != 50 {
		t.Errorf("max instances: %d %v", len(got), err)
	}
	got, err = Expand(root, Options{From: to.AddDate(1, 0, 0), To: to.AddDate(1, 0, 1), Display: ams})
	if err != nil || len(got) != 0 {
		t.Errorf("candidate cap: %d %v", len(got), err)
	}

	// EXDATE does not shorten COUNT.
	root = ics(t, "BEGIN:VEVENT\nUID:a\nDTSTART;TZID=Europe/Amsterdam:20260101T090000\nDURATION:PT1H\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;TZID=Europe/Amsterdam:20260102T090000\nEND:VEVENT")
	got, _ = Expand(root, Options{From: from, To: to, Display: ams})
	if len(got) != 2 || got[1].Start.Day() != 3 {
		t.Errorf("exdate with count: %d", len(got))
	}

	// A bad RRULE is an error, a bad EXDATE is ignored.
	if _, err := Expand(ics(t, "BEGIN:VEVENT\nUID:a\nDTSTART:20260101T090000Z\nRRULE:FREQ=SOMETIMES\nEND:VEVENT"), Options{From: from, To: to}); err == nil {
		t.Error("bad RRULE should fail")
	}
	if _, err := Expand(ics(t, "BEGIN:VEVENT\nUID:a\nDTSTART:20260101T090000Z\nEXDATE:nonsense\nEND:VEVENT"), Options{From: from, To: to}); err != nil {
		t.Errorf("bad EXDATE: %v", err)
	}

	// Overrides without a master are orphans; order is by start.
	root = ics(t, "BEGIN:VEVENT\nUID:b\nRECURRENCE-ID:20260105T090000Z\nDTSTART:20260105T100000Z\nDTEND:20260105T110000Z\nEND:VEVENT\n"+
		"BEGIN:VEVENT\nUID:a\nDTSTART:20260104T100000Z\nDTEND:20260104T110000Z\nEND:VEVENT")
	got, err = Expand(root, Options{From: from, To: to, Display: ams})
	if err != nil || len(got) != 2 || !got[1].Orphan || got[0].Orphan || got[0].RecurrenceID.IsZero() == false {
		t.Errorf("orphans: %+v %v", got, err)
	}
}

func TestTermOnlyRDATEAndAllDayExdate(t *testing.T) {
	ams := loc(t, "Europe/Amsterdam")
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, ams)
	to := time.Date(2026, 10, 10, 0, 0, 0, 0, ams)
	root := ics(t, "BEGIN:VEVENT\nUID:a\nDTSTART;VALUE=DATE:20261001\nRRULE:FREQ=DAILY;COUNT=9\nEXDATE;VALUE=DATE:20261003,20261004\nX-HARBOUR-TERM-ONLY:TRUE\nEND:VEVENT")
	got, err := Expand(root, Options{From: from, To: to, Display: ams, ClosedDay: func(d Date) bool { return d.Day == 6 }})
	if err != nil || len(got) != 6 {
		t.Errorf("all-day: %d %v", len(got), err)
	}
}
