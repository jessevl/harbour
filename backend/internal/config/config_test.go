// @file config_test.go
// @description Tests that HARBOUR_* variables are read, trimmed and defaulted as documented.
package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoadDefaults(t *testing.T) {
	c := Load(env(nil))
	if c.Dev || c.Fake || c.AllowAdminUI {
		t.Errorf("flags must default to false: %+v", c)
	}
	if c.JobWorkers != 2 || c.FakePassword != DefaultFakePassword {
		t.Errorf("defaults: workers %d, fake password %q", c.JobWorkers, c.FakePassword)
	}
}

func TestLoadReadsAndTrims(t *testing.T) {
	c := Load(env(map[string]string{
		"HARBOUR_DEV": "true", "HARBOUR_FAKE": "1", "HARBOUR_PUBLIC_URL": " https://home.example.org/ ",
		"HARBOUR_FAKE_PASSWORD": "secret-pass", "HARBOUR_JOB_WORKERS": "5", "HARBOUR_ALLOW_ADMIN_UI": "yes-please",
		"HARBOUR_SERVER_NAME": " Home ", "HARBOUR_ADMIN_EMAIL": " a@b.c ",
		"HARBOUR_RESET_ADMIN_EMAIL": " r@b.c ", "HARBOUR_RESET_ADMIN_PASSWORD": " keep spaces ", "HARBOUR_ADMIN_PASSWORD": " pw ", "TZ": " Europe/Amsterdam ",
	}))
	if !c.Dev || !c.Fake {
		t.Errorf("dev %v fake %v", c.Dev, c.Fake)
	}
	if c.PublicURL != "https://home.example.org" || c.ServerName != "Home" || c.AdminEmail != "a@b.c" {
		t.Errorf("trim: %+v", c)
	}
	if c.ResetAdminEmail != "r@b.c" || c.ResetAdminPassword != " keep spaces " || c.AdminPassword != " pw " || c.TimeZone != "Europe/Amsterdam" {
		t.Errorf("reset and admin variables: %+v", c)
	}
	if c.FakePassword != "secret-pass" || c.JobWorkers != 5 {
		t.Errorf("fake password %q workers %d", c.FakePassword, c.JobWorkers)
	}
	if c.AllowAdminUI {
		t.Error("an unparsable boolean is false")
	}
}

func TestLoadNowOnlyWithFake(t *testing.T) {
	const moment = "2026-11-09T07:30:00+01:00"
	if c := Load(env(map[string]string{"HARBOUR_NOW": moment})); !c.Now.IsZero() {
		t.Errorf("HARBOUR_NOW without HARBOUR_FAKE must be ignored: %v", c.Now)
	}
	c := Load(env(map[string]string{"HARBOUR_FAKE": "1", "HARBOUR_NOW": " " + moment + " "}))
	if c.Now.IsZero() || c.Now.UTC().Format("2006-01-02T15:04") != "2026-11-09T06:30" {
		t.Errorf("Now = %v", c.Now)
	}
	if c := Load(env(map[string]string{"HARBOUR_FAKE": "1", "HARBOUR_NOW": "tomorrow"})); !c.Now.IsZero() {
		t.Errorf("an unparsable HARBOUR_NOW is ignored: %v", c.Now)
	}
}

func TestSetupClaimSettings(t *testing.T) {
	cfg := Load(func(k string) string {
		return map[string]string{"HARBOUR_SETUP_TOKEN": " abc ", "HARBOUR_TRUSTED_PROXY_HEADERS": "X-Forwarded-For, ,X-Real-IP"}[k]
	})
	if cfg.SetupToken != "abc" || len(cfg.TrustedProxyHeaders) != 2 || cfg.TrustedProxyHeaders[1] != "X-Real-IP" {
		t.Fatalf("cfg = %+v", cfg)
	}
	if empty := Load(func(string) string { return "" }); empty.SetupToken != "" || empty.TrustedProxyHeaders != nil {
		t.Fatalf("empty cfg = %+v", empty)
	}
}

func TestPublicURLProblem(t *testing.T) {
	fine := []string{"https://home.example.org", "https://home.example.org:8443", "https://home.example.org/", "http://localhost:8070", "http://127.0.0.1:8070", "http://[::1]:8070"}
	for _, u := range fine {
		if p := PublicURLProblem(u); p != "" {
			t.Errorf("%q: %s", u, p)
		}
	}
	wrong := map[string]string{
		"":                              "not set",
		"http://home.example.org":       "plain http",
		"http://192.168.1.20:8070":      "plain http",
		"home.example.org":              "is not an address",
		"ftp://home.example.org":        "is not an address",
		"https://":                      "is not an address",
		"https://home.example.org/harb": "is not an address",
		"https://home.example.org/?a=1": "is not an address",
		"https://user:pw@example.org":   "is not an address",
		"https://home example.org":      "is not an address",
		"https://home.example.org#frag": "is not an address",
	}
	for u, want := range wrong {
		if p := PublicURLProblem(u); !strings.Contains(p, want) {
			t.Errorf("%q: %q, want it to say %q", u, p, want)
		}
	}
}

func TestParseSuiteApps(t *testing.T) {
	got := ParseSuiteApps(" Drift=https://drift.home , Lighthouse=http://lh.lan:8080, Bad, =https://x.y, Evil=javascript:alert(1), Ftp=ftp://h, Drift=https://again.home, NoHost=http://")
	want := []SuiteApp{{"drift", "Drift", "https://drift.home"}, {"lighthouse", "Lighthouse", "http://lh.lan:8080"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %+v", got)
	}
	if got := ParseSuiteApps(""); got == nil || len(got) != 0 {
		t.Errorf("unset = %#v", got)
	}
}

func TestValidateRefusesYardMisconfiguration(t *testing.T) {
	good := strings.Repeat("ab", 32)
	for name, vars := range map[string]map[string]string{
		"url without secret": {"HARBOUR_YARD_URL": "https://box.local"},
		"short secret":       {"HARBOUR_YARD_URL": "https://box.local", "HARBOUR_SUITE_SECRET": "abcd"},
		"non-hex secret":     {"HARBOUR_YARD_URL": "https://box.local", "HARBOUR_SUITE_SECRET": strings.Repeat("zz", 32)},
		"secret alone, bad":  {"HARBOUR_SUITE_SECRET": "abcd"},
	} {
		if err := Load(env(vars)).Validate(); err == nil {
			t.Errorf("%s: accepted, the app would fall back to password sign-in", name)
		}
	}
	for _, vars := range []map[string]string{nil, {"HARBOUR_YARD_URL": "https://box.local", "HARBOUR_SUITE_SECRET": good}} {
		if err := Load(env(vars)).Validate(); err != nil {
			t.Errorf("%v: %v", vars, err)
		}
	}
}
