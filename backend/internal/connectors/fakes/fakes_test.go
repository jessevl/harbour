// @file fakes_test.go
// @description Tests the fakes' network: the feed answers 304 to its validators, drops them on request, counts, refuses connections when down, and every host no fake serves is an error (nothing leaves the machine).
// Used by: go test.
package fakes_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"harbour/internal/connectors/fakes"
)

func get(t *testing.T, c *http.Client, url string, h map[string]string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	for k, v := range h {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestFeedValidatorsAndCounts(t *testing.T) {
	s := fakes.New()
	c := &http.Client{Transport: s.Transport()}
	resp, body := get(t, c, fakes.WorkFeedURL, nil)
	if resp.StatusCode != 200 || !strings.Contains(body, "Roadmap review") || resp.Header.Get("ETag") == "" || resp.Header.Get("Last-Modified") == "" {
		t.Fatalf("first download = %d %q %v", resp.StatusCode, body[:40], resp.Header)
	}
	etag, lm := resp.Header.Get("ETag"), resp.Header.Get("Last-Modified")
	if r, b := get(t, c, fakes.WorkFeedURL, map[string]string{"If-None-Match": etag}); r.StatusCode != 304 || b != "" {
		t.Errorf("If-None-Match = %d %q", r.StatusCode, b)
	}
	if r, _ := get(t, c, fakes.WorkFeedURL, map[string]string{"If-Modified-Since": lm}); r.StatusCode != 304 {
		t.Errorf("If-Modified-Since = %d", r.StatusCode)
	}
	s.ICS.Set(fakes.WorkFeedURL, "BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n")
	if r, _ := get(t, c, fakes.WorkFeedURL, map[string]string{"If-None-Match": etag}); r.StatusCode != 200 {
		t.Errorf("after a change = %d", r.StatusCode)
	}
	s.ICS.NoValidators(fakes.WorkFeedURL, true)
	r, _ := get(t, c, fakes.WorkFeedURL, map[string]string{"If-None-Match": `"anything"`})
	if r.StatusCode != 200 || r.Header.Get("ETag") != "" {
		t.Errorf("without validators = %d %v", r.StatusCode, r.Header)
	}
	if s.ICS.Requests() != 5 || s.ICS.NotModified() != 2 {
		t.Errorf("requests %d, 304s %d", s.ICS.Requests(), s.ICS.NotModified())
	}
	if r, _ := get(t, c, "https://outlook.office365.com/owa/calendar/none/calendar.ics", nil); r.StatusCode != 404 {
		t.Errorf("unknown feed = %d", r.StatusCode)
	}
}

func TestDownAndUnknownHosts(t *testing.T) {
	s := fakes.New()
	c := &http.Client{Transport: s.Transport()}
	s.ICS.Down(true)
	if _, msg := get(t, c, fakes.WorkFeedURL, nil); !strings.Contains(msg, "connection refused") {
		t.Errorf("down = %q", msg)
	}
	s.ICS.Down(false)
	if r, _ := get(t, c, fakes.WorkFeedURL, nil); r == nil || r.StatusCode != 200 {
		t.Error("up again failed")
	}
	for _, u := range []string{"https://example.com/", "https://graph.microsoft.example.org/v1.0/me", "https://www.googleapis.example.org/calendar/v3/users/me/calendarList",
		"https://caldav.icloud.example.org/", "http://169.254.169.254/latest/meta-data/"} {
		if r, msg := get(t, c, u, nil); r != nil || !strings.Contains(msg, "not a host any fake answers for") {
			t.Errorf("%s = %v %q, want a refusal", u, r, msg)
		}
	}
	// *.fake.harbour.test is a feed host.
	s.ICS.Set("https://x.fake.harbour.test/a.ics", "BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n")
	if r, _ := get(t, c, "https://x.fake.harbour.test/a.ics", nil); r == nil || r.StatusCode != 200 {
		t.Error("a fake.harbour.test feed is not served")
	}
}

func TestGoogleAndDAVHostsAreServed(t *testing.T) {
	s := fakes.New()
	c := &http.Client{Transport: s.Transport()}
	if r, _ := get(t, c, "https://www.googleapis.com/calendar/v3/users/me/calendarList", nil); r == nil || r.StatusCode != 401 {
		t.Errorf("google without a token = %v, want 401", r)
	}
	for _, host := range []string{"caldav.icloud.com", "contacts.icloud.com", "p42-caldav.icloud.com", "p42-contacts.icloud.com", "dav.fake.harbour.test"} {
		if r, _ := get(t, c, "https://"+host+"/", nil); r == nil || r.StatusCode != 200 && r.StatusCode != 401 {
			t.Errorf("%s = %v", host, r)
		}
	}
	s.Google.Down(true)
	if _, msg := get(t, c, "https://oauth2.googleapis.com/token", nil); !strings.Contains(msg, "connection refused") {
		t.Errorf("google down = %q", msg)
	}
	s.ICloud.Down(true)
	if _, msg := get(t, c, "https://caldav.icloud.com/", nil); !strings.Contains(msg, "connection refused") {
		t.Errorf("icloud down = %q", msg)
	}
	if err := s.Google.Control("nonsense"); err == nil {
		t.Error("an unknown control was accepted")
	}
}
