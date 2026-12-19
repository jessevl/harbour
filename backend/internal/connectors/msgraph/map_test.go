// @file map_test.go
// @description Golden tests of the Graph mapping (testdata/graph/*.json to .ics and .vcf; run with -update to rewrite them and read the diff), and the way back: a weekly series with a moved and a cancelled occurrence, an all-day event in a Windows zone, a Teams meeting with an HTML body, a contact, recurrence patterns both ways, and what is never sent (attendees, the read-only meeting).
// Used by: go test.
package msgraph

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"harbour/internal/contentline"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "graph", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", "graph", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test -update)", err)
	}
	if strings.ReplaceAll(string(want), "\r\n", "\n") != strings.ReplaceAll(string(got), "\r\n", "\n") {
		t.Errorf("%s differs:\n--- want\n%s\n--- got\n%s", name, want, got)
	}
}

type eventFixture struct {
	Master     obj   `json:"master"`
	Exceptions []obj `json:"exceptions"`
}

func eventICS(t *testing.T, name string) (eventFixture, []byte) {
	t.Helper()
	var f eventFixture
	if err := json.Unmarshal(readFixture(t, name+".json"), &f); err != nil {
		t.Fatal(err)
	}
	data, err := eventToICS(f.Master, f.Exceptions)
	if err != nil {
		t.Fatal(err)
	}
	return f, data
}

func TestGoldenEvents(t *testing.T) {
	for _, name := range []string{"weekly-series", "allday", "teams-meeting"} {
		t.Run(name, func(t *testing.T) {
			_, data := eventICS(t, name)
			golden(t, name+".ics", data)
			if _, err := contentline.Parse(data); err != nil {
				t.Errorf("the mapped text does not parse: %v", err)
			}
		})
	}
}

func TestGoldenContact(t *testing.T) {
	var c obj
	if err := json.Unmarshal(readFixture(t, "contact.json"), &c); err != nil {
		t.Fatal(err)
	}
	data, err := contactToVCard(c)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "contact.vcf", data)
	back, err := vcardToGraph(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"displayName", "givenName", "surname", "title", "nickName", "mobilePhone", "companyName", "department", "jobTitle", "personalNotes", "spouseName"} {
		if str(back[k]) != str(c[k]) {
			t.Errorf("%s = %q, want %q", k, str(back[k]), str(c[k]))
		}
	}
	if len(asList(back["emailAddresses"])) != 2 || len(asList(back["homePhones"])) != 1 || len(asList(back["businessPhones"])) != 1 {
		t.Errorf("lists = %v %v %v", back["emailAddresses"], back["homePhones"], back["businessPhones"])
	}
	if str(back["birthday"]) != "1985-05-17T00:00:00Z" || str(sub(back, "homeAddress")["city"]) != "Utrecht" || len(sub(back, "businessAddress")) != 0 {
		t.Errorf("birthday %v home %v business %v", back["birthday"], back["homeAddress"], back["businessAddress"])
	}
	if l := asList(back["imAddresses"]); len(l) != 1 {
		t.Errorf("imAddresses (kept as X-HARBOUR-GRAPH) = %v", back["imAddresses"])
	}
}

func TestSeriesKeepsItsExceptionAndCancelledOccurrence(t *testing.T) {
	_, data := eventICS(t, "weekly-series")
	text := string(data)
	for _, want := range []string{"RRULE:FREQ=WEEKLY;BYDAY=TU;WKST=MO;UNTIL=20261229T225959Z", "DTSTART;TZID=Europe/Berlin:20261110T090000", "EXDATE;TZID=Europe/Berlin:20261124T090000",
		"RECURRENCE-ID;TZID=Europe/Berlin:20261117T090000", "DTSTART;TZID=Europe/Berlin:20261117T103000", "SUMMARY:Team stand-up (moved)"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if strings.Count(text, "UID:040000008200E00074C5B7101A82E00800000000SERIES") != 2 {
		t.Errorf("the override must carry the series' UID:\n%s", text)
	}
	pe, err := icsToGraph(data)
	if err != nil {
		t.Fatal(err)
	}
	if !pe.Series || len(pe.Overrides) != 1 || len(pe.Exdates) != 1 {
		t.Fatalf("series %v overrides %d exdates %d", pe.Series, len(pe.Overrides), len(pe.Exdates))
	}
	if !pe.Overrides[0].RID.Equal(time.Date(2026, 11, 17, 8, 0, 0, 0, time.UTC)) || !pe.Exdates[0].Equal(time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("rid %v exdate %v", pe.Overrides[0].RID, pe.Exdates[0])
	}
	rec := sub(pe.Master, "recurrence")
	if str(sub(rec, "pattern")["type"]) != "weekly" || str(sub(rec, "range")["endDate"]) != "2026-12-29" {
		t.Errorf("recurrence = %v", rec)
	}
	if got := str(sub(pe.Overrides[0].Payload, "start")["dateTime"]); got != "2026-11-17T10:30:00" {
		t.Errorf("override start = %s", got)
	}
	if got := str(sub(pe.Master, "start")["timeZone"]); got != "Europe/Berlin" {
		t.Errorf("master zone = %s", got)
	}
	if pe.Master["attendees"] != nil || pe.Master["organizer"] != nil {
		t.Error("attendees and the organizer must never be sent")
	}
}

func TestAllDayAndTeamsRoundTrip(t *testing.T) {
	_, data := eventICS(t, "allday")
	if !strings.Contains(string(data), "DTSTART;VALUE=DATE:20261112") || !strings.Contains(string(data), "DTEND;VALUE=DATE:20261113") || !strings.Contains(string(data), "CLASS:PRIVATE") {
		t.Errorf("all-day:\n%s", data)
	}
	pe, err := icsToGraph(data)
	if err != nil {
		t.Fatal(err)
	}
	if pe.Master["isAllDay"] != true || str(sub(pe.Master, "start")["dateTime"]) != "2026-11-12T00:00:00" || str(sub(pe.Master, "end")["dateTime"]) != "2026-11-13T00:00:00" ||
		str(pe.Master["showAs"]) != "free" || str(pe.Master["sensitivity"]) != "private" {
		t.Errorf("all-day payload = %v", pe.Master)
	}

	_, teams := eventICS(t, "teams-meeting")
	text := string(teams)
	if !strings.Contains(text, "X-HARBOUR-GRAPH;X-FIELD=onlineMeeting:") || !strings.Contains(text, "X-FIELD=importance:") || !strings.Contains(text, "STATUS:TENTATIVE") {
		t.Errorf("teams:\n%s", text)
	}
	if strings.Contains(descriptionLine(text), "color:red") || !strings.Contains(text, "DESCRIPTION:Agenda:\\nBudget & hiring\\n\\nSee you there") {
		t.Errorf("the HTML body was not reduced to text:\n%s", text)
	}
	pe, err = icsToGraph(teams)
	if err != nil {
		t.Fatal(err)
	}
	if b := sub(pe.Master, "body"); str(b["contentType"]) != "html" || !strings.Contains(str(b["content"]), "<style>") {
		t.Errorf("an unedited description must send the original HTML back, got %v", b)
	}
	if _, has := pe.Master["onlineMeeting"]; has {
		t.Error("onlineMeeting is read-only at Graph and must not be sent")
	}
	if pe.Master["importance"] != "high" || pe.Master["isOnlineMeeting"] != true || str(pe.Master["showAs"]) != "tentative" {
		t.Errorf("payload = %v", pe.Master)
	}
	edited := strings.Replace(text, "See you there", "See you at ten", 1)
	pe, _ = icsToGraph([]byte(edited))
	if b := sub(pe.Master, "body"); str(b["contentType"]) != "text" || !strings.Contains(str(b["content"]), "See you at ten") {
		t.Errorf("an edited description is sent as text, got %v", b)
	}
}

func TestRecurrenceBothWays(t *testing.T) {
	start := time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC) // a Thursday
	for _, rule := range []string{"FREQ=DAILY;INTERVAL=2;COUNT=5", "FREQ=WEEKLY;BYDAY=MO,WE;WKST=MO", "FREQ=MONTHLY;BYMONTHDAY=12", "FREQ=MONTHLY;BYDAY=2TU",
		"FREQ=MONTHLY;BYDAY=-1FR", "FREQ=YEARLY;BYMONTH=11;BYMONTHDAY=12", "FREQ=YEARLY;BYMONTH=11;BYDAY=4TH", "FREQ=WEEKLY;INTERVAL=2;BYDAY=TH;WKST=SU;UNTIL=20270101T225959Z"} {
		rec, ok := recurrenceOf(rule, start, "UTC")
		if !ok {
			t.Errorf("%s: no pattern", rule)
			continue
		}
		got := rruleOf(rec, false, time.UTC)
		if strings.Contains(rule, "UNTIL") { // the end date is in the event's zone: 22:59:59Z is Jan 1 23:59:59 in Berlin, 23:59:59Z in UTC
			got = rruleOf(rec, false, mustLoc(t, "Europe/Berlin"))
		}
		if got != rule {
			t.Errorf("%s -> %v -> %s", rule, rec, got)
		}
	}
	for _, rule := range []string{"FREQ=HOURLY", "FREQ=MONTHLY;BYMONTHDAY=1,15", "FREQ=WEEKLY;BYWEEKNO=3", "FREQ=MONTHLY;BYDAY=1MO;BYSETPOS=2;BYHOUR=3"} {
		if _, ok := recurrenceOf(rule, start, "UTC"); ok {
			t.Errorf("%s must be refused: Graph has no pattern for it", rule)
		}
	}
}

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	l, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestHTMLToText(t *testing.T) {
	got := htmlToText("<div>Hello&nbsp;<b>world</b></div><script>alert(1)</script><p>Next &lt;line&gt;</p><ul><li>a</li><li>b</li></ul>")
	if got != "Hello world\nNext <line>\na\nb" {
		t.Errorf("htmlToText = %q", got)
	}
}

// descriptionLine is the DESCRIPTION line of the first event, unfolded.
func descriptionLine(text string) string {
	text = strings.ReplaceAll(text, "\r\n ", "")
	text = strings.ReplaceAll(text, "\n ", "")
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "DESCRIPTION:") {
			return l
		}
	}
	return ""
}
