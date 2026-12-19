// @file ics.go
// @description ICS feed connectors: creating one from a link (the first download within 30 seconds), the sealed link, what a feed says about itself (suggested interval, free/busy only), and the feed part of a connector's JSON.
// Used by: routes.go (POST /api/connect/ics, PATCH url), internal/seed.
//
// A feed's link is a capability (whoever holds it reads the calendar), so it is sealed with the other tokens and only a
// masked form is shown: the host and the last path segment.
package connectors

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/migrations"
)

// ValidationError is a refused field (400).
type ValidationError struct{ Field, Message string }

func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }

// ErrPending: the first download took longer than 30 seconds and finishes as a job (202).
var ErrPending = errors.New("connectors: the first check finishes in the background")

// ICSSpec is the body of POST /api/connect/ics.
type ICSSpec struct {
	URL      string
	Name     string
	Schedule *Schedule
	For      string // "me" (default) or "family"
	Work     *bool  // a private work calendar; true by default for "me"
	Hue      string
}

// feedJSON is the stored `feed` column.
type feedJSON struct {
	Display        string `json:"display"`
	SuggestedEvery string `json:"suggestedEvery"`
	Details        string `json:"details"`
	LastCheckedAt  string `json:"lastCheckedAt"`
	LastChangedAt  string `json:"lastChangedAt"`
	LastStatus     int    `json:"lastStatus"`
}

// FeedView is the `feed` object of GET /api/connectors/{id}.
type FeedView struct {
	Display        string  `json:"display"`
	Every          string  `json:"every"`
	During         string  `json:"during"`
	SuggestedEvery *string `json:"suggestedEvery"`
	LastCheckedAt  string  `json:"lastCheckedAt"`
	LastChangedAt  string  `json:"lastChangedAt"`
	Details        string  `json:"details"`
	LastStatus     int     `json:"lastStatus"`
	// For is "family" for a feed the whole household reads and "me" for one of its owner; Work is true for a private work calendar.
	For  string `json:"for"`
	Work bool   `json:"work"`
}

// normalizeFeedURL accepts https and webcal links; webcal is fetched as https.
func normalizeFeedURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return nil, &ValidationError{Field: "url", Message: "enter the calendar link"}
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "webcal", "webcals":
		u.Scheme = "https"
	default:
		return nil, &ValidationError{Field: "url", Message: "the link must start with https or webcal"}
	}
	if u.User != nil {
		return nil, &ValidationError{Field: "url", Message: "the link must not hold a password"}
	}
	return u, nil
}

// displayURL is the link as shown: the host, then the last path segment, the rest masked.
func displayURL(u *url.URL) string {
	last := path.Base(u.Path)
	if last == "." || last == "/" || last == "" {
		return u.Host
	}
	if strings.Trim(path.Dir(u.Path), "/") == "" {
		return u.Host + "/" + last
	}
	return u.Host + "/…/••••••/" + last
}

func accountOf(u *url.URL, raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return u.Host + "#" + hex.EncodeToString(sum[:4])
}

// shortAccount is the account as shown: a feed's host without the suffix that keeps two feeds of one host apart.
func shortAccount(account string) string {
	if i := strings.IndexByte(account, '#'); i >= 0 {
		return account[:i]
	}
	return account
}

// CreateICS makes an ICS connector with its read-only collection and checks it once. It returns ErrPending when the first
// download is still running after 30 seconds. A feed that gives no calendar (ErrNotCalendar) or is over 10 MiB
// (ErrTooLarge) leaves nothing behind.
func (r *Registry) CreateICS(ctx context.Context, user *core.Record, spec ICSSpec) (*core.Record, error) {
	u, err := normalizeFeedURL(spec.URL)
	if err != nil {
		return nil, err
	}
	family := spec.For == "family"
	if spec.For != "" && spec.For != "me" && !family {
		return nil, &ValidationError{Field: "for", Message: "me or family"}
	}
	if family && user.GetString("role") != "adult" {
		return nil, &ValidationError{Field: "for", Message: "only adults add a family calendar"}
	}
	work := !family
	if spec.Work != nil {
		work = *spec.Work && !family
	}
	name := strings.TrimSpace(spec.Name)
	if name == "" {
		name = "Calendar"
		if work {
			name = "Work"
		}
	}
	if len(name) > 100 {
		return nil, &ValidationError{Field: "name", Message: "1 to 100 characters"}
	}
	hue := spec.Hue
	if hue == "" {
		hue = "gray"
	}
	if !slices.Contains(migrations.Hues, hue) {
		return nil, &ValidationError{Field: "hue", Message: "one of the ten hues"}
	}
	sched := Schedule{Every: "30m", During: "always"}
	if work {
		sched.During = "workdays"
	}
	if spec.Schedule != nil {
		if err := checkSchedule(*spec.Schedule); err != nil {
			return nil, err
		}
		sched = *spec.Schedule
	}
	normalized := u.String()

	col, err := r.app.FindCollectionByNameOrId("connectors")
	if err != nil {
		return nil, fmt.Errorf("find connectors: %w", err)
	}
	rec := core.NewRecord(col)
	rec.Set("id", core.GenerateDefaultRandomId())
	rec.Set("user", user.Id)
	rec.Set("provider", "ics")
	rec.Set("account", accountOf(u, normalized))
	rec.Set("label", name)
	rec.Set("state", "connecting")
	rec.Set("permissions", Permissions{Calendar: "read", Contacts: "none"})
	rec.Set("copyMode", "copy")
	rec.Set("newEventsTo", "family")
	rec.Set("schedule", sched)
	rec.Set("feed", feedJSON{Display: displayURL(u), Details: "all"})
	rec.Set("remotes", []Known{{ID: "feed", Kind: "calendar", Name: name, Primary: true, Selected: true}})
	rec.Set("scopes", []string{})
	rec.Set("failCount", 0)
	if err := r.seal(rec, &Tokens{URL: normalized}); err != nil {
		return nil, err
	}
	if err := r.app.Save(rec); err != nil {
		if isUnique(err) {
			return nil, &ValidationError{Field: "url", Message: "this calendar link is already connected"}
		}
		return nil, fmt.Errorf("save connector: %w", err)
	}
	owner := user.Id
	if family {
		owner = ""
	}
	c, err := r.newCollection(ctx, calstore.Collection{Owner: owner, Kind: "calendar", Component: "VEVENT", Name: name, Hue: hue, Order: 11,
		Source: "ics", Connector: rec.Id, Remote: "feed", Work: work, LeaveOut: work})
	if err != nil {
		_ = r.app.Delete(rec)
		return nil, fmt.Errorf("create the feed's calendar: %w", err)
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, err := r.Sync(cctx, rec.Id); err != nil {
		switch {
		case errors.Is(err, ErrNotCalendar), errors.Is(err, ErrTooLarge):
			_ = r.dropCollection(ctx, c.ID)
			_ = r.app.Delete(rec)
			return nil, err
		case errors.Is(cctx.Err(), context.DeadlineExceeded):
			r.enqueueAt(ctx, rec.Id, r.Now(), true)
			return rec, ErrPending
		}
		// The feed could not be reached right now: the connector is kept, its state says so and the checks go on.
	}
	return r.load(rec.Id)
}

// ReplaceFeedURL replaces the link of a feed (the seed's Replace) and checks it at once.
func (r *Registry) ReplaceFeedURL(ctx context.Context, rec *core.Record, raw string) error {
	u, err := normalizeFeedURL(raw)
	if err != nil {
		return err
	}
	unlock := r.lock(rec.Id)
	cur, err := r.load(rec.Id)
	if err != nil {
		unlock()
		return err
	}
	if err := r.seal(cur, &Tokens{URL: u.String()}); err != nil {
		unlock()
		return err
	}
	var f feedJSON
	getJSON(cur, "feed", &f)
	f.Display = displayURL(u)
	cur.Set("feed", f)
	cur.Set("account", accountOf(u, u.String()))
	cur.Set("state", "connecting")
	cur.Set("stateWords", "")
	cur.Set("failCount", 0)
	if err := r.app.Save(cur); err != nil {
		unlock()
		if isUnique(err) {
			return &ValidationError{Field: "url", Message: "this calendar link is already connected"}
		}
		return fmt.Errorf("save connector: %w", err)
	}
	// The validators belong to the old link: forget them so the new one is downloaded in full.
	colls, _ := r.collections(cur.Id)
	for _, c := range colls {
		_ = r.saveCursor(c.ID, cur.Id, cursor{}, false)
	}
	unlock()
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, err := r.Sync(cctx, rec.Id); err != nil && (errors.Is(err, ErrNotCalendar) || errors.Is(err, ErrTooLarge)) {
		return err
	}
	return nil
}

func isUnique(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "unique")
}

func checkSchedule(s Schedule) error {
	if _, ok := everyValues[s.Every]; !ok {
		return &ValidationError{Field: "schedule.every", Message: "5m, 15m, 30m, 1h, 3h or 1d"}
	}
	if s.During != "always" && s.During != "workdays" {
		return &ValidationError{Field: "schedule.during", Message: "always or workdays"}
	}
	return nil
}

// keepFeed stores what the feed said about itself.
func (r *Registry) keepFeed(rec *core.Record, info *FeedInfo) {
	var f feedJSON
	getJSON(rec, "feed", &f)
	f.SuggestedEvery, f.Details = info.SuggestedEvery, info.Details
	rec.Set("feed", f)
}

// touchFeed records a check of a feed: when, and what the server answered (304 for an unchanged feed).
func (r *Registry) touchFeed(rec *core.Record, st Stats) {
	if rec.GetString("provider") != "ics" {
		return
	}
	var f feedJSON
	getJSON(rec, "feed", &f)
	now := r.Now().UTC().Format(time.RFC3339)
	f.LastCheckedAt, f.LastStatus = now, st.Status
	if st.Any() || f.LastChangedAt == "" {
		f.LastChangedAt = now
	}
	rec.Set("feed", f)
}

func feedView(app core.App, rec *core.Record, loc *time.Location) *FeedView {
	if rec.GetString("provider") != "ics" {
		return nil
	}
	var f feedJSON
	getJSON(rec, "feed", &f)
	s := scheduleOf(rec)
	family, work := feedKind(app, rec.Id)
	for_ := "me"
	if family {
		for_ = "family"
	}
	v := &FeedView{Display: f.Display, Every: s.Every, During: s.During, Details: f.Details, LastStatus: f.LastStatus, For: for_, Work: work}
	if f.SuggestedEvery != "" {
		v.SuggestedEvery = &f.SuggestedEvery
	}
	conv := func(s string) string {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t.In(loc).Format(time.RFC3339)
		}
		return ""
	}
	v.LastCheckedAt, v.LastChangedAt = conv(f.LastCheckedAt), conv(f.LastChangedAt)
	if v.Details == "" {
		v.Details = "all"
	}
	return v
}

// feedKind says whether a feed is the family's (its calendar has no owner) and whether it is a work calendar.
func feedKind(app core.App, connector string) (family, work bool) {
	var row struct {
		Owner string `db:"owner"`
		Work  bool   `db:"work"`
	}
	if err := app.DB().NewQuery("SELECT owner, work FROM dav_collections WHERE connector = {:c} LIMIT 1").Bind(dbx.Params{"c": connector}).One(&row); err != nil {
		return false, false
	}
	return row.Owner == "", row.Work
}

// isFamilyFeed is true for an ICS feed that the whole household reads: any adult may remove it.
func (r *Registry) isFamilyFeed(rec *core.Record) bool {
	if rec.GetString("provider") != "ics" {
		return false
	}
	family, _ := feedKind(r.app, rec.Id)
	return family
}
