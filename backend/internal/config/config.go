// @file config.go
// @description Runtime configuration read from HARBOUR_* environment variables.
//
// Registration is never open (people come from the first run and from invitations), so there is no switch for it. Fake
// and FakePassword drive the seeded demo household. The data directory is PocketBase's own (--dir), not a setting here.
// Used by: cmd/harbour, internal/server, internal/household, internal/seed.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DefaultFakePassword is the password of the fake household's sign-ins when HARBOUR_FAKE_PASSWORD is not set.
const DefaultFakePassword = "harbour-dev-only"

var suiteSecretPattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// Config holds every setting read from the environment.
type Config struct {
	// Dev enables development behaviour: automigrate and an open admin UI.
	Dev bool
	// ServerName is how the sign-in screen names this server (HARBOUR_SERVER_NAME); empty uses the host the browser asked for.
	ServerName string
	// PublicURL is the address people reach Harbour at (HARBOUR_PUBLIC_URL, no trailing slash). Invitation links and the
	// links in account e-mails start with it; empty uses the host of the request.
	PublicURL string
	// SetupToken is HARBOUR_SETUP_TOKEN, the one-time token of Yard's setup claim (64 hex characters). Never logged. Empty:
	// first run is the ordinary setup.
	SetupToken string
	// SetupSecret is not read from the environment: the server fills it at start with a one-time secret for the first
	// setup (see server/setupsecret.go) when no household exists and neither HARBOUR_SETUP_TOKEN nor HARBOUR_ADMIN_* is
	// set. Tests may preset it. Never logged; printed once to stdout inside the setup link.
	SetupSecret string
	// SetupSecretExpires is when it stops working.
	SetupSecretExpires time.Time
	// TrustedProxyHeaders is HARBOUR_TRUSTED_PROXY_HEADERS (e.g. X-Forwarded-For): the headers PocketBase reads the client
	// address from. Empty keeps PocketBase's own setting.
	TrustedProxyHeaders []string
	// Contact is how people reach whoever runs this server (HARBOUR_CONTACT), such as a name or an e-mail address. The
	// sign-in page shows it under "Ask the person who runs this server".
	Contact string
	// AllowAdminUI exposes the PocketBase admin UI (/_/) outside dev mode.
	AllowAdminUI bool
	// AdminEmail and AdminPassword (HARBOUR_ADMIN_*), when both are set, a database without people and no setup token, create the household's owner and so its superuser. Never logged.
	AdminEmail    string
	AdminPassword string
	// ResetAdminPassword and ResetAdminEmail (HARBOUR_RESET_ADMIN_*) set the password of the person with that e-mail
	// address, or of the owner without one, at start. The password is never trimmed and never logged.
	ResetAdminPassword string
	ResetAdminEmail    string
	// TimeZone is TZ, the zone of the household that HARBOUR_ADMIN_* creates; empty is UTC.
	TimeZone string
	// FrontendDir overrides where the built SPA is served from.
	FrontendDir string
	// JobWorkers caps how many background jobs run at once (default 2). Connector checks and moves share all but one of
	// them, so sending mail always finds a free one (jobs.Options.Priority).
	JobWorkers int
	// Fake seeds the demo household once (HARBOUR_FAKE=1), for development and the e2e suite.
	Fake bool
	// FakePassword is the password of the fake household's sign-ins (HARBOUR_FAKE_PASSWORD).
	FakePassword string
	// SuiteApps is HARBOUR_SUITE_APPS, the other suite apps installed beside Harbour ("Name=https://address" pairs, comma-separated), which Yard keeps current. It feeds the rail's app switcher; empty shows none.
	SuiteApps []SuiteApp
	// YardURL (HARBOUR_YARD_URL, no trailing slash) and SuiteSecret (HARBOUR_SUITE_SECRET, 64 hex, never logged) together
	// make Harbour managed by Yard: people come from Yard and sign in with it. Either alone leaves Harbour standalone.
	YardURL     string
	SuiteSecret string
	// CompassURL and CompassToken (HARBOUR_COMPASS_URL, HARBOUR_COMPASS_TOKEN; the token never logged) are where the
	// suite's AI service is and Harbour's token for it, handed out by Yard. Either set locks Settings › Compass's
	// address and token; both empty leave them to Settings, and with nothing set Harbour has no AI features.
	CompassURL   string
	CompassToken string
	// Now fixes the clock the family and calendar code asks (HARBOUR_NOW, RFC 3339). It is honoured only together with HARBOUR_FAKE=1, so the e2e suite can sit in the seed week; the zero value means the real clock.
	Now time.Time
}

// Load reads the configuration through getenv (os.Getenv in production).
// Boolean variables accept the values understood by strconv.ParseBool; anything else is false.
func Load(getenv func(string) string) Config {
	password := getenv("HARBOUR_FAKE_PASSWORD")
	if password == "" {
		password = DefaultFakePassword
	}
	fake := envBool(getenv, "HARBOUR_FAKE")
	var now time.Time
	if fake {
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(getenv("HARBOUR_NOW"))); err == nil {
			now = t
		}
	}
	return Config{
		Dev:                 envBool(getenv, "HARBOUR_DEV"),
		ServerName:          strings.TrimSpace(getenv("HARBOUR_SERVER_NAME")),
		PublicURL:           strings.TrimRight(strings.TrimSpace(getenv("HARBOUR_PUBLIC_URL")), "/"),
		SetupToken:          strings.TrimSpace(getenv("HARBOUR_SETUP_TOKEN")),
		TrustedProxyHeaders: splitList(getenv("HARBOUR_TRUSTED_PROXY_HEADERS")),
		Contact:             strings.TrimSpace(getenv("HARBOUR_CONTACT")),
		AllowAdminUI:        envBool(getenv, "HARBOUR_ALLOW_ADMIN_UI"),
		AdminEmail:          strings.TrimSpace(getenv("HARBOUR_ADMIN_EMAIL")),
		AdminPassword:       getenv("HARBOUR_ADMIN_PASSWORD"),
		ResetAdminPassword:  getenv("HARBOUR_RESET_ADMIN_PASSWORD"),
		ResetAdminEmail:     strings.TrimSpace(getenv("HARBOUR_RESET_ADMIN_EMAIL")),
		TimeZone:            strings.TrimSpace(getenv("TZ")),
		FrontendDir:         strings.TrimSpace(getenv("HARBOUR_FRONTEND_DIR")),
		JobWorkers:          envInt(getenv, "HARBOUR_JOB_WORKERS", 2),
		Fake:                fake,
		FakePassword:        password,
		SuiteApps:           ParseSuiteApps(getenv("HARBOUR_SUITE_APPS")),
		YardURL:             strings.TrimRight(strings.TrimSpace(getenv("HARBOUR_YARD_URL")), "/"),
		SuiteSecret:         strings.TrimSpace(getenv("HARBOUR_SUITE_SECRET")),
		CompassURL:          strings.TrimSpace(getenv("HARBOUR_COMPASS_URL")),
		CompassToken:        strings.TrimSpace(getenv("HARBOUR_COMPASS_TOKEN")),
		Now:                 now,
	}
}

// Managed reports whether Yard manages this Harbour: both HARBOUR_YARD_URL and HARBOUR_SUITE_SECRET are set.
func (c Config) Managed() bool { return c.YardURL != "" && c.SuiteSecret != "" }

// envInt reads a positive integer, falling back to def for missing, malformed or non-positive values.
func envInt(getenv func(string) string, key string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(getenv(key)))
	if err != nil || n < 1 {
		return def
	}
	return n
}

func envBool(getenv func(string) string, key string) bool {
	v, err := strconv.ParseBool(strings.TrimSpace(getenv(key)))
	return err == nil && v
}

// splitList splits a comma-separated list, dropping blanks.
func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// PublicURLProblem says what is wrong with a server address (HARBOUR_PUBLIC_URL, or the household's own), or "" when
// nothing is. An address is wrong when it is unset, not an http or https URL with a host and nothing after it, or plain
// http to anything but this machine: phones refuse to sync over http, and links in it would travel unencrypted.
func PublicURLProblem(u string) string {
	if u == "" {
		return "HARBOUR_PUBLIC_URL is not set: links, QR codes and device setups use the address each browser happens to use, and Google's sign-in cannot be set up. Set it to the address people reach Harbour at, such as https://home.example.org."
	}
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" || p.Hostname() == "" || p.User != nil || (p.Path != "" && p.Path != "/") || p.RawQuery != "" || p.Fragment != "" {
		return fmt.Sprintf("HARBOUR_PUBLIC_URL %q is not an address such as https://home.example.org (a scheme and a host, nothing after them): links built from it will not work.", u)
	}
	if p.Scheme == "http" && !isLoopback(p.Hostname()) {
		return fmt.Sprintf("HARBOUR_PUBLIC_URL %q is plain http: phones refuse to sync calendars and contacts over it outside your own network. Put Harbour behind HTTPS and use the https address.", u)
	}
	return ""
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// SuiteApp is one suite app in the app switcher: ID is the lowercased name, URL an http(s) address.
type SuiteApp struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// ParseSuiteApps reads "Name=https://address" pairs separated by commas. Pairs without a name, without "=" or with an
// address that is not an absolute http(s) URL are skipped, and so is a name already seen.
func ParseSuiteApps(s string) []SuiteApp {
	out := []SuiteApp{}
	seen := map[string]bool{}
	for _, pair := range strings.Split(s, ",") {
		name, addr, ok := strings.Cut(pair, "=")
		name, addr = strings.TrimSpace(name), strings.TrimSpace(addr)
		if !ok || name == "" {
			continue
		}
		u, err := url.Parse(addr)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			continue
		}
		id := strings.ToLower(name)
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, SuiteApp{ID: id, Name: name, URL: addr})
	}
	return out
}

// Validate refuses a half-set or malformed Yard configuration, so a mistake never leaves the app standalone with
// password sign-in: HARBOUR_SUITE_SECRET, when set, must be 64 hex characters, and HARBOUR_YARD_URL needs it.
func (c Config) Validate() error {
	if c.SuiteSecret != "" && !suiteSecretPattern.MatchString(c.SuiteSecret) {
		return errors.New("HARBOUR_SUITE_SECRET must be 64 hex characters (32 random bytes)")
	}
	if c.YardURL != "" && c.SuiteSecret == "" {
		return errors.New("HARBOUR_YARD_URL is set but HARBOUR_SUITE_SECRET is not: set both to be managed by Yard, or neither")
	}
	return nil
}
