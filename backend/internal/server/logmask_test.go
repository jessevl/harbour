// @file logmask_test.go
// @description No row of PocketBase's request log holds the token of an invitation, care-answer, device-setup or image-proxy link, in its message, url or referer.
// Used by: go test.
package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/logger"

	"harbour/internal/config"
	"harbour/internal/testutil"
)

func TestMaskTokens(t *testing.T) {
	for in, want := range map[string]string{
		"https://h.example/invite/abc-DEF_1": "https://h.example/invite/[token]",
		"/api/invitations/abc/accept":        "/api/invitations/[token]/accept",
		"/api/care/answers/abc?a=yes":        "/api/care/answers/[token]?a=yes",
		"/answer/abc?a=no":                   "/answer/[token]?a=no",
		"/api/devices/setup/abc":             "/api/devices/setup/[token]",
		"/api/mail/img/abc":                  "/api/mail/img/[token]",
		"/api/feed/abc/calendar.ics":         "/api/feed/[token]/calendar.ics",
		"/api/server/backup-files/abc":       "/api/server/backup-files/[token]",
		"https://h.example/claim/abc-DEF_1":  "https://h.example/claim/[token]",
		"/api/claim/abc/accept":              "/api/claim/[token]/accept",
		"/api/calendar/range?from=1":         "/api/calendar/range?from=1",
	} {
		if got := maskTokens(in); got != want {
			t.Errorf("maskTokens(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRequestLogHoldsNoLinkTokens(t *testing.T) {
	s := newTestServer(t, config.Config{})
	st := s.App.Settings()
	st.Logs.MaxDays, st.Logs.MinLevel = 5, -10
	if err := s.App.Save(st); err != nil {
		t.Fatal(err)
	}
	const marker = "SECRETTOKENMARKER0123456789"
	paths := []struct{ method, url string }{
		{"GET", "/api/invitations/" + marker},
		{"GET", "/api/care/answers/" + marker},
		{"GET", "/api/devices/setup/" + marker},
		{"GET", "/api/mail/img/" + marker},
		{"GET", "/api/server/backup-files/" + marker},
		{"GET", "/invite/" + marker},
		{"GET", "/claim/" + marker},
		{"GET", "/api/claim/" + marker},
		{"POST", "/api/claim/" + marker + "/accept"},
	}
	for _, p := range paths {
		s.Do(testutil.Request{Method: p.method, URL: p.url, Headers: map[string]string{"Referer": "https://h.example/invite/" + marker}})
	}
	rows := func() ([]core.Log, int) {
		if h, ok := s.App.Logger().Handler().(*logger.BatchHandler); ok {
			h.WriteAll(context.WithValue(context.Background(), logger.BlockKey, true))
		}
		var logs []core.Log
		if err := s.App.AuxDB().NewQuery("SELECT id, message, data FROM _logs").All(&logs); err != nil {
			t.Fatal(err)
		}
		return logs, len(logs)
	}
	var logs []core.Log
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		var n int
		if logs, n = rows(); n >= len(paths) {
			break
		}
	}
	if len(logs) < len(paths) {
		t.Fatalf("only %d request log rows, want %d: the test would prove nothing", len(logs), len(paths))
	}
	for _, l := range logs {
		if strings.Contains(l.Message, marker) || strings.Contains(l.Data.String(), marker) {
			t.Errorf("the log keeps a token: %q %v", l.Message, l.Data)
		}
	}
}

func TestClaimKeepsTokenAndLinkOutOfTheLog(t *testing.T) {
	const token = "feedfacefeedfacefeedfacefeedfacefeedfacefeedfacefeedfacefeedface"
	s := newTestServer(t, config.Config{SetupToken: token, PublicURL: "https://h.example"})
	st := s.App.Settings()
	st.Logs.MaxDays, st.Logs.MinLevel = 5, -10
	if err := s.App.Save(st); err != nil {
		t.Fatal(err)
	}
	body := `{"household":{"name":"H","timeZone":"UTC"},"admin":{"name":"A","email":"a@example.com"},"publicUrl":"https://h.example"}`
	rec := s.Do(testutil.Request{Method: "POST", URL: "/api/setup/claim", Body: body, Headers: map[string]string{"X-Setup-Token": token}})
	if rec.Code != 200 {
		t.Fatalf("claim: %d %s", rec.Code, rec.Body)
	}
	link := decode(t, rec)["url"].(string)
	secret := link[strings.LastIndex(link, "/")+1:]
	s.Do(testutil.Request{Method: "GET", URL: "/api/claim/" + secret, Headers: map[string]string{"X-Setup-Token": token}})
	s.Do(testutil.Request{Method: "POST", URL: "/api/setup/claim", Body: body, Headers: map[string]string{"X-Setup-Token": token}})
	var logs []core.Log
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if h, ok := s.App.Logger().Handler().(*logger.BatchHandler); ok {
			h.WriteAll(context.WithValue(context.Background(), logger.BlockKey, true))
		}
		logs = nil
		if err := s.App.AuxDB().NewQuery("SELECT id, message, data FROM _logs").All(&logs); err != nil {
			t.Fatal(err)
		}
		if len(logs) >= 3 {
			break
		}
	}
	if len(logs) < 3 {
		t.Fatalf("only %d log rows: the test would prove nothing", len(logs))
	}
	for _, l := range logs {
		all := l.Message + l.Data.String()
		if strings.Contains(all, token) || strings.Contains(all, secret) {
			t.Errorf("the log keeps the setup token or the claim link: %q %v", l.Message, l.Data)
		}
	}
}

// maskTokens is the log mask, for the table above.
func maskTokens(s string) string { return logMask.Mask(s) }
