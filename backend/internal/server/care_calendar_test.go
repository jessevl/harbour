// @file care_calendar_test.go
// @description The Care calendar through the assembled server: listed over CalDAV and read-only (PUT is 403 need-privileges), a sync token `c.<hash>` that changes with a rule and with the day, ETags that stay for unchanged objects; in /api/calendar/range only when asked for and not counted by the status line, redacted per viewer; and the rows of the visibility matrix for the hints and push exits.
// Used by: go test; the matrix rows are registered from init like the other care rows.
package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"harbour/internal/calendar"
	"harbour/internal/devices"
	"harbour/internal/household"
	"harbour/internal/testutil"
)

func init() {
	none := func(*mObject) bool { return false }
	for _, name := range []string{"PUSH ask", "PUSH answer", "PUSH checkin", "PUSH away", "PUSH mail", "PUSH reminder"} {
		exits[name] = exitRunner{carries: none}
	}
}

var (
	syncTokenRe = regexp.MustCompile(`<(?:\w+:)?sync-token>([^<]*)<`)
	responseRe  = regexp.MustCompile(`<(?:\w+:)?response>`)
	hrefRe      = regexp.MustCompile(`href>([^<]*)<`)
	getetagRe   = regexp.MustCompile(`getetag>([^<]*)<`)
)

func (w *careWorld) davAuth(t *testing.T, who string) string {
	t.Helper()
	rec, err := w.srv.App.FindRecordById("users", w.ids[who])
	if err != nil {
		t.Fatal(err)
	}
	svc := devices.New(w.srv.App, func() string { return "https://home.example.org" })
	c, err := svc.Create(context.Background(), &household.Person{ID: rec.Id, Role: household.Role(rec.GetString("role")), Admin: rec.GetBool("admin"), Email: rec.Email()},
		devices.CreateInput{Name: "care-test", Platform: "ios"})
	if err != nil {
		t.Fatalf("device for %s: %v", who, err)
	}
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(rec.Email()+":"+c.Password))
}

func (w *careWorld) dav(auth, method, path string, depth string, body string) (int, string) {
	h := map[string]string{"Authorization": auth}
	if depth != "" {
		h["Depth"] = depth
	}
	rec := w.srv.Do(testutil.Request{Method: method, URL: path, Headers: h, Body: body, ContentType: "application/xml"})
	return rec.Code, rec.Body.String()
}

func syncBody(token string) string {
	return `<?xml version="1.0"?><D:sync-collection xmlns:D="DAV:"><D:sync-token>` + token + `</D:sync-token><D:sync-level>1</D:sync-level><D:prop><D:getetag/></D:prop></D:sync-collection>`
}

func (w *careWorld) etags(t *testing.T, auth, path string) map[string]string {
	t.Helper()
	code, body := w.dav(auth, "PROPFIND", path, "1", `<?xml version="1.0"?><D:propfind xmlns:D="DAV:"><D:prop><D:getetag/></D:prop></D:propfind>`)
	if code != 207 {
		t.Fatalf("PROPFIND %s: %d %s", path, code, body)
	}
	out := map[string]string{}
	for _, resp := range strings.Split(body, "response>") {
		href, tag := hrefRe.FindStringSubmatch(resp), getetagRe.FindStringSubmatch(resp)
		if href != nil && tag != nil {
			out[href[1]] = tag[1]
		}
	}
	return out
}

func pinNovember(t *testing.T, day int) {
	t.Helper()
	old := calendar.Now
	calendar.Now = func() time.Time { return time.Date(2026, 11, day, 7, 42, 0, 0, time.FixedZone("CET", 3600)) }
	t.Cleanup(func() { calendar.Now = old })
}

func (w *careWorld) expectStatus(t *testing.T, who, method, url, body string, out any) {
	t.Helper()
	code, b := w.do(who, method, url, body)
	if code != 200 && code != 201 {
		t.Fatalf("%s %s as %s: %d %s", method, url, who, code, b)
	}
	if out != nil {
		if err := json.Unmarshal([]byte(b), out); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCareCalendarOverDAV(t *testing.T) {
	pinNovember(t, 9)
	w := newCareWorld(t)
	jelle := w.davAuth(t, "jelle")
	home := "/dav/calendars/" + w.ids["jelle"] + "/"
	care := home + "care/"

	code, body := w.dav(jelle, "PROPFIND", home, "1", `<?xml version="1.0"?><D:propfind xmlns:D="DAV:"><D:prop><D:displayname/></D:prop></D:propfind>`)
	if code != 207 || !strings.Contains(body, care) {
		t.Fatalf("the home does not list the Care calendar: %d %s", code, body)
	}
	before := w.etags(t, jelle, care)
	if len(before) < 100 {
		t.Fatalf("the Care calendar holds %d objects", len(before))
	}

	// Read-only: no write of any kind, with need-privileges.
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//T//EN\r\nBEGIN:VEVENT\r\nUID:x1\r\nDTSTAMP:20261101T100000Z\r\nDTSTART:20261110T090000Z\r\nDTEND:20261110T100000Z\r\nSUMMARY:x\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	rec := w.srv.Do(testutil.Request{Method: "PUT", URL: care + "x1.ics", Headers: map[string]string{"Authorization": jelle}, Body: ics, ContentType: "text/calendar"})
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), "need-privileges") {
		t.Errorf("PUT: %d %s", rec.Code, rec.Body.String())
	}
	for href := range before {
		if strings.HasSuffix(href, ".ics") {
			if code, _ := w.dav(jelle, "DELETE", href, "", ""); code != 403 {
				t.Errorf("DELETE %s: %d", href, code)
			}
			break
		}
	}

	// The sync token is c.<hash>; the same token is current until something changes.
	code, body = w.dav(jelle, "REPORT", care, "", syncBody(""))
	m := syncTokenRe.FindStringSubmatch(body)
	if code != 207 || m == nil || !strings.Contains(m[1], ":c.") {
		t.Fatalf("sync: %d token %v", code, m)
	}
	token := m[1]
	if n := len(responseRe.FindAllString(body, -1)); n != len(before) {
		t.Errorf("initial sync lists %d, PROPFIND %d", n, len(before))
	}
	if code, body := w.dav(jelle, "REPORT", care, "", syncBody(token)); code != 207 || len(responseRe.FindAllString(body, -1)) != 0 || !strings.Contains(body, token) {
		t.Errorf("an unchanged token: %d %s", code, body)
	}

	// A rule changes: the old token is invalid, the new one differs, and only some ETags move.
	var plan struct {
		Rules []struct {
			ID, Kind string
			Weekday  int
		}
	}
	w.expectStatus(t, "jelle", "GET", "/api/care/plan?date=2026-11-09", "", &plan)
	ruleID := ""
	for _, r := range plan.Rules {
		if r.Kind == "day" && r.Weekday == 3 {
			ruleID = r.ID
		}
	}
	w.expectStatus(t, "jelle", "PATCH", "/api/care/rules/"+ruleID, `{"to":"17:30"}`, nil)
	if code, body := w.dav(jelle, "REPORT", care, "", syncBody(token)); code != 403 || !strings.Contains(body, "valid-sync-token") {
		t.Errorf("a token from before the change: %d %s", code, body)
	}
	_, body = w.dav(jelle, "REPORT", care, "", syncBody(""))
	m2 := syncTokenRe.FindStringSubmatch(body)
	if m2 == nil || m2[1] == token {
		t.Fatalf("the token did not change with the rule")
	}
	after := w.etags(t, jelle, care)
	same, moved := 0, 0
	for href, tag := range after {
		if before[href] == tag {
			same++
		} else {
			moved++
		}
	}
	if same < len(after)/2 || moved == 0 {
		t.Errorf("ETags: %d unchanged, %d changed", same, moved)
	}

	// The day rolls over: the token is stale without any edit.
	calendar.Now = func() time.Time { return time.Date(2026, 11, 10, 7, 42, 0, 0, time.FixedZone("CET", 3600)) }
	if code, _ := w.dav(jelle, "REPORT", care, "", syncBody(m2[1])); code != 403 {
		t.Errorf("the token survived midnight: %d", code)
	}
}

type rangeAnswer struct {
	Collections []struct{ ID string }
	Instances   []struct {
		Collection, Summary, Transp string
		ReadOnly                    bool
	}
	Status struct{ Events int }
}

func TestCareCalendarInRange(t *testing.T) {
	pinNovember(t, 9)
	w := newCareWorld(t)
	var colls []struct {
		ID, Slug, Computed string
		ReadOnly           bool
	}
	w.expectStatus(t, "jelle", "GET", "/api/calendar/collections", "", &colls)
	careID, otherID := "", ""
	for _, c := range colls {
		if c.Slug == "care" {
			careID = c.ID
			if c.Computed != "care" || !c.ReadOnly {
				t.Errorf("the care collection = %+v", c)
			}
		} else if c.Slug == "family" {
			otherID = c.ID
		}
	}
	if careID == "" || otherID == "" {
		t.Fatal("no care or family collection")
	}
	url := "/api/calendar/range?from=2026-11-09&to=2026-11-16"
	var plain, withCare rangeAnswer
	w.expectStatus(t, "jelle", "GET", url, "", &plain)
	w.expectStatus(t, "jelle", "GET", url+"&collections="+careID, "", &withCare)
	for _, in := range plain.Instances {
		if in.Collection == careID {
			t.Fatal("the default range lists the Care calendar")
		}
	}
	if len(withCare.Instances) < 20 {
		t.Fatalf("asked for, the range holds %d instances", len(withCare.Instances))
	}
	for _, in := range withCare.Instances {
		if in.Collection != careID || !in.ReadOnly || !strings.EqualFold(in.Transp, "transparent") {
			t.Fatalf("instance = %+v", in)
		}
	}
	if withCare.Status.Events != 0 {
		t.Errorf("the status line counts the Care calendar: %d", withCare.Status.Events)
	}
	var both, alone rangeAnswer
	w.expectStatus(t, "jelle", "GET", url+"&collections="+careID+","+otherID, "", &both)
	w.expectStatus(t, "jelle", "GET", url+"&collections="+otherID, "", &alone)
	if both.Status.Events != alone.Status.Events {
		t.Errorf("status with care %d, without %d", both.Status.Events, alone.Status.Events)
	}
	var nina rangeAnswer
	w.expectStatus(t, "nina", "GET", url+"&collections="+careID, "", &nina)
	if len(nina.Instances) == 0 {
		t.Error("Nina sees no care")
	}
	for _, in := range nina.Instances {
		if strings.Contains(in.Summary, "Pip") || strings.Contains(in.Summary, "Tim ") {
			t.Errorf("Nina is given %q", in.Summary)
		}
	}
	if code, _ := w.do("anonymous", "GET", url+"&collections="+careID, ""); code != 401 {
		t.Errorf("anonymous: %d", code)
	}
}
