// @file redact_test.go
// @description Redaction goldens: every golden event fixture of the calstore client files at busy, busy-place and titles, with RedactCalendar and RedactEvent agreeing; plus the rules for hidden overrides, time zones and ETags.
// Update the goldens with `go test ./internal/visibility -update` and look at the diff; a changed golden needs a reason in the commit message.
package visibility

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
	"harbour/internal/household"
)

var update = flag.Bool("update", false, "rewrite golden files")

const clients = "../calstore/testdata/clients"

func fixtures(t *testing.T) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(clients, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".ics") {
			return err
		}
		base := filepath.Base(path)
		for _, derived := range []string{".after.", ".carried.", ".dav-strip.", ".tick.", ".untick.", ".rename.", ".reorder."} {
			if strings.Contains(base, derived) {
				return nil
			}
		}
		out = append(out, path)
		return nil
	})
	if err != nil || len(out) < 10 {
		t.Fatalf("fixtures: %d found (%v)", len(out), err)
	}
	return out
}

var (
	other = Viewer{Kind: "user", User: "mila0000000000a", Role: household.RoleAdult}
	coll  = &calstore.Collection{ID: "c1", Owner: "jelle0000000000", Kind: "calendar", Component: "VEVENT"}
)

func compare(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing golden %s (run with -update): %v", path, err)
	}
	if string(want) != string(got) {
		t.Errorf("%s differs:\n--- want\n%s\n--- got\n%s", path, want, got)
	}
}

func TestRedactionGoldens(t *testing.T) {
	svc := New(nil, nil) // ComponentLevel and RedactCalendar never touch the database
	for _, path := range fixtures(t) {
		name := strings.TrimSuffix(filepath.Base(path), ".ics")
		dir := strings.TrimPrefix(filepath.ToSlash(filepath.Dir(path)), clients+"/")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, level := range []Level{Busy, BusyPlace, Titles} {
			t.Run(dir+"/"+name+"/"+level.String(), func(t *testing.T) {
				root, err := contentline.Parse(contentline.Normalize(data))
				if err != nil {
					t.Skipf("fixture does not parse: %v", err)
				}
				work := strings.Contains(name, "outlook") || strings.Contains(name, "google")
				c := *coll
				c.Work = work
				red := RedactCalendar(root, level, &c, other, svc)
				if red == nil {
					t.Fatal("a visible event was redacted away")
				}
				compare(t, filepath.Join("testdata", "redact", dir, name+"."+level.String()+".ics"), red.Bytes())
				checkTwin(t, root, red, level, &c)
			})
		}
		t.Run(dir+"/"+name+"/everything", func(t *testing.T) {
			root, err := contentline.Parse(contentline.Normalize(data))
			if err != nil {
				t.Skip()
			}
			red := RedactCalendar(root, Everything, coll, other, svc)
			if red == nil || string(red.Bytes()) != string(root.Bytes()) {
				t.Error("everything must return the stored bytes")
			}
		})
	}
}

// checkTwin asserts that RedactEvent of the model equals the model read back from the redacted tree.
func checkTwin(t *testing.T, root, red *contentline.Component, level Level, c *calstore.Collection) {
	t.Helper()
	display := time.UTC
	master, _, err := ical.Read(root, display)
	if err != nil {
		return // not an event: no event model
	}
	got, _, err := ical.Read(red, display)
	if err != nil {
		t.Fatalf("read redacted: %v", err)
	}
	m, _ := masterOf(root)
	want := RedactEventAt(master, level, PlaceCategory(m, c.Work))
	// The model reads defaults for lines the level drops; compare only what the twin keeps.
	for _, side := range []*ical.Event{&want, &got} {
		side.Created, side.LastModified = "", ""
		side.TermOnly = false
	}
	a, _ := json.Marshal(want)
	b, _ := json.Marshal(got)
	if string(a) != string(b) {
		t.Errorf("RedactEvent and RedactCalendar disagree:\n twin: %s\n tree: %s", a, b)
	}
	// Without a conference property the plain twin agrees too.
	if m.Get("CONFERENCE") == nil && m.Get("X-GOOGLE-CONFERENCE") == nil && m.Get("X-MICROSOFT-SKYPETEAMSMEETINGURL") == nil {
		p, _ := json.Marshal(func() ical.Event {
			e := RedactEvent(master, level, c.Work)
			e.Created, e.LastModified, e.TermOnly = "", "", false
			return e
		}())
		if string(p) != string(b) {
			t.Errorf("RedactEvent (plain) and RedactCalendar disagree:\n twin: %s\n tree: %s", p, b)
		}
	}
}

func masterOf(root *contentline.Component) (*contentline.Component, bool) {
	for _, ch := range root.Children {
		if ch.Name == "VEVENT" && ch.Get("RECURRENCE-ID") == nil {
			return ch, true
		}
	}
	for _, ch := range root.Children {
		if ch.Name == "VEVENT" {
			return ch, true
		}
	}
	return contentline.NewComponent("VEVENT"), false
}

const weekly = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//x//EN\r\nX-WR-CALNAME:Secret\r\n" +
	"BEGIN:VTIMEZONE\r\nTZID:Europe/Amsterdam\r\nEND:VTIMEZONE\r\n" +
	"BEGIN:VTIMEZONE\r\nTZID:America/New_York\r\nEND:VTIMEZONE\r\n" +
	"BEGIN:VEVENT\r\nUID:w1\r\nDTSTAMP:20261101T000000Z\r\nDTSTART;TZID=Europe/Amsterdam:20261103T160000\r\nDTEND;TZID=Europe/Amsterdam:20261103T170000\r\n" +
	"RRULE:FREQ=WEEKLY\r\nSUMMARY:T-weekly\r\nLOCATION:L-weekly\r\nDESCRIPTION:N-weekly\r\nX-HARBOUR-FOR:abc\r\nX-WR-ANYTHING:x\r\n" +
	"BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:A-weekly\r\nTRIGGER:-PT15M\r\nEND:VALARM\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:w1\r\nDTSTAMP:20261101T000000Z\r\nRECURRENCE-ID;TZID=Europe/Amsterdam:20261110T160000\r\nDTSTART;TZID=Europe/Amsterdam:20261110T160000\r\n" +
	"DTEND;TZID=Europe/Amsterdam:20261110T170000\r\nSUMMARY:T-private-override\r\nCLASS:PRIVATE\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func TestHiddenOverrideBecomesExdateAndTimeZonesFollowKeptLines(t *testing.T) {
	svc := New(nil, nil)
	root, err := contentline.Parse([]byte(weekly))
	if err != nil {
		t.Fatal(err)
	}
	c := *coll
	c.LeaveOut = true
	red := RedactCalendar(root, Everything, &c, other, svc)
	out := string(red.Bytes())
	if strings.Contains(out, "T-private-override") || strings.Contains(out, "RECURRENCE-ID") {
		t.Errorf("the private override leaked:\n%s", out)
	}
	if !strings.Contains(out, "EXDATE;TZID=Europe/Amsterdam:20261110T160000") {
		t.Errorf("the hidden override must leave an EXDATE:\n%s", out)
	}
	if !strings.Contains(out, "T-weekly") || !strings.Contains(out, "A-weekly") {
		t.Errorf("a viewer at everything keeps the master whole:\n%s", out)
	}

	// Without leave-out the override is capped at busy, not removed.
	c.LeaveOut = false
	red = RedactCalendar(root, Everything, &c, other, svc)
	out = string(red.Bytes())
	if strings.Contains(out, "T-private-override") || !strings.Contains(out, "RECURRENCE-ID") || !strings.Contains(out, "SUMMARY:Busy") {
		t.Errorf("a private override shows as busy:\n%s", out)
	}

	// At busy: only the time zone named by a kept line stays, and X- lines, alarms and the wrapper's extras go.
	red = RedactCalendar(root, Busy, &c, other, svc)
	out = string(red.Bytes())
	for _, gone := range []string{"New_York", "X-WR-", "X-HARBOUR-FOR", "VALARM", "L-weekly", "N-weekly", "T-weekly"} {
		if strings.Contains(out, gone) {
			t.Errorf("busy kept %q:\n%s", gone, out)
		}
	}
	if !strings.Contains(out, "TZID:Europe/Amsterdam") || !strings.Contains(out, "RRULE:FREQ=WEEKLY") {
		t.Errorf("busy lost its zone or rule:\n%s", out)
	}
}

func TestPlaceCategory(t *testing.T) {
	cases := []struct {
		body string
		work bool
		want string
	}{
		{"LOCATION:Room 4", true, "office"},
		{"LOCATION:Room 4", false, "out"},
		{"LOCATION:Online\r\nDESCRIPTION:join https://us02web.zoom.us/j/1", false, "online"},
		{"LOCATION:Room 4\r\nURL:https://teams.microsoft.com/l/meetup", true, "online"},
		{"X-GOOGLE-CONFERENCE:https://meet.google.com/x", true, "online"},
		{"CONFERENCE;VALUE=URI:https://example.org/room", false, "online"},
		{"SUMMARY:No place", true, ""},
	}
	for _, tc := range cases {
		root, err := contentline.Parse([]byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:x\r\n" + tc.body + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"))
		if err != nil {
			t.Fatal(err)
		}
		if got := PlaceCategory(root.Children[0], tc.work); got != tc.want {
			t.Errorf("%q work=%v: %q, want %q", tc.body, tc.work, got, tc.want)
		}
	}
}

func TestRedactedETag(t *testing.T) {
	if RedactedETag(`"a"`, Everything) != `"a"` || RedactedETag(`"a"`, Hidden) != "" {
		t.Error("everything keeps the stored ETag and hidden has none")
	}
	b, bp, ti := RedactedETag(`"a"`, Busy), RedactedETag(`"a"`, BusyPlace), RedactedETag(`"a"`, Titles)
	if b == bp || bp == ti || b == ti || b == `"a"` {
		t.Errorf("levels must differ: %s %s %s", b, bp, ti)
	}
	if b != RedactedETag(`"a"`, Busy) || b == RedactedETag(`"b"`, Busy) {
		t.Error("the redacted ETag follows the stored one and is stable")
	}
}

// The car flag is not private detail: it survives from titles up and is dropped at busy and busy-place, in the
// JSON model and in the stored text alike.
func TestCarFlagByLevel(t *testing.T) {
	ev := ical.Event{UID: "u", Summary: "Gym", Car: true, Start: &ical.DateTime{DateTime: "2026-11-12T07:30:00", TZID: "Europe/Amsterdam"}}
	for level, want := range map[Level]bool{Busy: false, BusyPlace: false, Titles: true, Everything: true} {
		if got := RedactEventAt(ev, level, "").Car; got != want {
			t.Errorf("%s: car = %v, want %v", level, got, want)
		}
	}
	root, err := contentline.Parse([]byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:u\r\nDTSTART:20261112T073000Z\r\nSUMMARY:Gym\r\nX-HARBOUR-CAR:TRUE\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	svc := New(nil, nil)
	c := calstore.Collection{}
	for level, want := range map[Level]bool{Busy: false, BusyPlace: false, Titles: true} {
		red := RedactCalendar(root, level, &c, Viewer{}, svc)
		if got := strings.Contains(string(red.Bytes()), "X-HARBOUR-CAR"); got != want {
			t.Errorf("%s: stored text has the flag = %v, want %v", level, got, want)
		}
	}
}
