// @file backups_test.go
// @description Tests of the backup endpoints against a temporary app: admins list and make backups (in the background, one at a time) while adults, kids and anonymous callers are refused; only the owner downloads through a one-time, one-minute link, removes and schedules; malformed and unknown names are 404s; the nightly cron follows the household's time zone. That the mail cache stays out is tested in internal/mail (backup_test.go).
package backup

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/household"
	"harbour/internal/testutil"
)

type world struct {
	s                   *testutil.Server
	svc                 *Service
	owner, admin, adult string
	kid                 string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{}
	w.s = testutil.NewServer(t, func(app *tests.TestApp) {
		household.RegisterHooks(app) // the first admin becomes the owner
		w.svc = New(app)
		w.svc.RegisterHooks(app)
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			RegisterRoutes(se.Router, w.svc)
			return se.Next()
		})
	})
	testutil.CreateHousehold(t, w.s.App)
	w.owner = testutil.Token(t, testutil.CreateAdmin(t, w.s.App, "jelle@example.com"))
	w.admin = testutil.Token(t, testutil.CreateAdmin(t, w.s.App, "mila@example.com"))
	w.adult = testutil.Token(t, testutil.CreateAdult(t, w.s.App, "jan@example.com"))
	w.kid = testutil.Token(t, testutil.CreateKid(t, w.s.App, "nina@example.com"))
	return w
}

func (w *world) view(t *testing.T, token string) View {
	t.Helper()
	rec := w.s.Get("/api/server/backups", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	var v View
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (w *world) make(t *testing.T, token string) string {
	t.Helper()
	rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/server/backups", Token: token})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("make: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	w.svc.Wait()
	return out.Name
}

func TestWhoMayDoWhat(t *testing.T) {
	w := newWorld(t)
	for who, token := range map[string]string{"adult": w.adult, "kid": w.kid} {
		if rec := w.s.Get("/api/server/backups", token); rec.Code != http.StatusForbidden {
			t.Errorf("%s lists backups: %d", who, rec.Code)
		}
		if rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/server/backups", Token: token}); rec.Code != http.StatusForbidden {
			t.Errorf("%s makes a backup: %d", who, rec.Code)
		}
	}
	if rec := w.s.Get("/api/server/backups", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d", rec.Code)
	}
	name := w.make(t, w.admin) // an admin who is not the owner may make one
	v := w.view(t, w.admin)
	if v.CanManage || v.Owner != "Jelle" || len(v.Backups) != 1 || v.Backups[0].Key != name {
		t.Errorf("the admin's view: %+v", v)
	}
	for _, req := range []testutil.Request{
		{Method: http.MethodDelete, URL: "/api/server/backups/" + name},
		{Method: http.MethodPost, URL: "/api/server/backups/" + name + "/link"},
		{Method: http.MethodPut, URL: "/api/server/backups/schedule", Body: `{"enabled":true,"keep":7}`},
	} {
		req.Token = w.admin
		if rec := w.s.Do(req); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s as an admin who is not the owner: %d", req.Method, req.URL, rec.Code)
		}
	}
	if !w.view(t, w.owner).CanManage {
		t.Error("the owner cannot manage backups")
	}
}

func TestMakeListDownloadOnceAndDelete(t *testing.T) {
	w := newWorld(t)
	name := w.make(t, w.owner)
	if !strings.HasPrefix(name, "harbour_") || !keyPattern.MatchString(name) {
		t.Fatalf("name %q", name)
	}
	v := w.view(t, w.owner)
	if len(v.Backups) != 1 || v.Backups[0].Size == 0 || v.Backups[0].Modified == "" || v.Backups[0].Auto || v.Making != nil || v.Failed != "" {
		t.Fatalf("after the backup: %+v", v)
	}

	rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/server/backups/" + name + "/link", Token: w.owner})
	if rec.Code != http.StatusOK {
		t.Fatalf("link: %d %s", rec.Code, rec.Body)
	}
	var link struct {
		URL string `json:"url"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &link)
	got := w.s.Get(link.URL, "")
	if got.Code != http.StatusOK || !strings.Contains(got.Header().Get("Content-Disposition"), name) || got.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("download: %d %v", got.Code, got.Header())
	}
	zr, err := zip.NewReader(bytes.NewReader(got.Body.Bytes()), int64(got.Body.Len()))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	found := false
	for _, f := range zr.File {
		found = found || f.Name == "data.db"
	}
	if !found {
		t.Error("the backup has no data.db")
	}
	if again := w.s.Get(link.URL, ""); again.Code != http.StatusNotFound {
		t.Errorf("a link works twice: %d", again.Code)
	}

	if rec := w.s.Do(testutil.Request{Method: http.MethodDelete, URL: "/api/server/backups/" + name, Token: w.owner}); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if v := w.view(t, w.owner); len(v.Backups) != 0 {
		t.Errorf("still listed: %v", v.Backups)
	}
}

func TestUnknownAndMalformedNames(t *testing.T) {
	w := newWorld(t)
	for _, key := range []string{"nothing.zip", "..%2Fdata.db", "x"} {
		for _, req := range []testutil.Request{
			{Method: http.MethodDelete, URL: "/api/server/backups/" + key},
			{Method: http.MethodPost, URL: "/api/server/backups/" + key + "/link"},
		} {
			req.Token = w.owner
			if rec := w.s.Do(req); rec.Code != http.StatusNotFound {
				t.Errorf("%s %s: %d", req.Method, req.URL, rec.Code)
			}
		}
	}
	if rec := w.s.Get("/api/server/backup-files/nope", ""); rec.Code != http.StatusNotFound {
		t.Errorf("an unknown link: %d", rec.Code)
	}
}

func TestOneBackupAtATime(t *testing.T) {
	w := newWorld(t)
	w.s.App.Store().Set(core.StoreKeyActiveBackup, "@auto_pb_backup_harbour_1.zip") // the cron is making one
	if rec := w.s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/server/backups", Token: w.admin}); rec.Code != http.StatusConflict {
		t.Errorf("a second backup: %d", rec.Code)
	}
	if m := w.view(t, w.admin).Making; m == nil || m.Name != "@auto_pb_backup_harbour_1.zip" {
		t.Errorf("making = %+v", m)
	}
	w.s.App.Store().Remove(core.StoreKeyActiveBackup)
}

func TestLinksExpire(t *testing.T) {
	w := newWorld(t)
	name := w.make(t, w.owner)
	clock := time.Now()
	w.svc.now = func() time.Time { return clock }
	token, err := w.svc.Link(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(2 * time.Minute)
	if rec := w.s.Get("/api/server/backup-files/"+token, ""); rec.Code != http.StatusNotFound {
		t.Errorf("an expired link: %d", rec.Code)
	}
}

func TestSchedule(t *testing.T) {
	w := newWorld(t)
	put := func(body string) (int, Schedule) {
		rec := w.s.Do(testutil.Request{Method: http.MethodPut, URL: "/api/server/backups/schedule", Token: w.owner, Body: body})
		var s Schedule
		_ = json.Unmarshal(rec.Body.Bytes(), &s)
		return rec.Code, s
	}
	if code, _ := put(`{"enabled":true,"keep":0}`); code != http.StatusBadRequest {
		t.Errorf("keep 0: %d", code)
	}
	if code, _ := put(`{"enabled":true,"keep":31}`); code != http.StatusBadRequest {
		t.Errorf("keep 31: %d", code)
	}
	code, s := put(`{"enabled":true,"keep":5}`)
	if code != http.StatusOK || !s.Enabled || s.Keep != 5 || s.Custom {
		t.Fatalf("on: %d %+v", code, s)
	}
	if b := w.s.App.Settings().Backups; b.Cron == "" || b.CronMaxKeep != 5 {
		t.Errorf("settings: %+v", b)
	}
	if v := w.view(t, w.admin); !v.Schedule.Enabled || v.Schedule.Keep != 5 {
		t.Errorf("the list's schedule: %+v", v.Schedule)
	}
	code, s = put(`{"enabled":false,"keep":5}`)
	if code != http.StatusOK || s.Enabled || w.s.App.Settings().Backups.Cron != "" {
		t.Errorf("off: %d %+v", code, s)
	}
	// A schedule set in the dashboard is shown as such.
	settings := w.s.App.Settings()
	settings.Backups.Cron = "0 */6 * * *"
	if err := w.s.App.Save(settings); err != nil {
		t.Fatal(err)
	}
	if v := w.view(t, w.owner); !v.Schedule.Custom {
		t.Errorf("a dashboard cron: %+v", v.Schedule)
	}
}

func TestNightlyCronFollowsTheHouseholdsZone(t *testing.T) {
	winter := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	summer := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		zone string
		now  time.Time
		want string
	}{
		{"Europe/Amsterdam", winter, "15 1 * * *"},
		{"Europe/Amsterdam", summer, "15 0 * * *"},
		{"America/New_York", winter, "15 7 * * *"},
		{"Asia/Kolkata", winter, "45 20 * * *"},
		{"", winter, "15 2 * * *"},
		{"Not/AZone", winter, "15 2 * * *"},
	} {
		if got := NightlyCron(c.zone, c.now); got != c.want {
			t.Errorf("%s %s: %q, want %q", c.zone, c.now.Month(), got, c.want)
		}
	}
}
