// @file rows.go
// @description Reading and writing the `connectors` rows: the sealed tokens, permissions, schedule and known remote collections, and the collections that belong to a connector.
// Used by: every file of this package.
//
// Tokens are sealed with context `connectors/<id>/tokens` and stored as base64. They are opened only when a run needs
// them (open) and never put in a log line or an error text.
package connectors

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// ErrNoConnector is a connector that does not exist.
var ErrNoConnector = errors.New("connectors: no such connector")

// Permissions is what Harbour may do at the provider.
type Permissions struct {
	Calendar string `json:"calendar"` // write, read or none
	Contacts string `json:"contacts"`
	Mail     bool   `json:"mail"`
}

// Schedule is how often a connector is checked.
type Schedule struct {
	Every  string `json:"every"`  // 5m, 15m, 30m, 1h, 3h, 1d
	During string `json:"during"` // always or workdays
}

// Known is a calendar or address book the provider has (or had: Gone); Selected ones have a collection in Harbour.
type Known struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Hue      string `json:"hue"`
	Primary  bool   `json:"primary"`
	Selected bool   `json:"selected"`
	// Gone: the provider's last listing left it out. Its collection keeps its copy and is not synced (listing.go).
	Gone bool `json:"gone,omitempty"`
	// EmptySince: when its full listings started to come back empty while Harbour held its objects (RFC 3339, UTC).
	EmptySince string `json:"emptySince,omitempty"`
}

// everyValues are the checks the person can choose, with their durations.
var everyValues = map[string]time.Duration{"5m": 5 * time.Minute, "15m": 15 * time.Minute, "30m": 30 * time.Minute, "1h": time.Hour, "3h": 3 * time.Hour, "1d": 24 * time.Hour}

func (s Schedule) interval() time.Duration {
	if d, ok := everyValues[s.Every]; ok {
		return d
	}
	return 30 * time.Minute
}

func (r *Registry) load(id string) (*core.Record, error) {
	rec, err := r.app.FindRecordById("connectors", id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNoConnector
		}
		return nil, fmt.Errorf("load connector %s: %w", id, err)
	}
	return rec, nil
}

func sealContext(id string) string { return "connectors/" + id + "/tokens" }

// open opens a connector's tokens.
func (r *Registry) open(rec *core.Record) (*Tokens, error) {
	t := &Tokens{}
	raw := rec.GetString("tokens")
	if raw == "" {
		return t, nil
	}
	box, err := r.box()
	if err != nil {
		return nil, err
	}
	sealed, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("connector %s: unreadable tokens", rec.Id)
	}
	plain, err := box.Open(sealed, sealContext(rec.Id))
	if err != nil {
		return nil, fmt.Errorf("connector %s: cannot open tokens: %w", rec.Id, err)
	}
	if err := json.Unmarshal(plain, t); err != nil {
		return nil, fmt.Errorf("connector %s: unreadable tokens", rec.Id)
	}
	return t, nil
}

// seal seals tokens into the record (not saved).
func (r *Registry) seal(rec *core.Record, t *Tokens) error {
	box, err := r.box()
	if err != nil {
		return err
	}
	plain, err := json.Marshal(t)
	if err != nil {
		return fmt.Errorf("encode tokens: %w", err)
	}
	sealed, err := box.Seal(plain, sealContext(rec.Id))
	if err != nil {
		return err
	}
	rec.Set("tokens", base64.StdEncoding.EncodeToString(sealed))
	return nil
}

func getJSON(rec *core.Record, field string, into any) {
	raw := rec.GetString(field)
	if raw == "" {
		return
	}
	_ = json.Unmarshal([]byte(raw), into) // an unreadable column reads as its zero value
}

func permissionsOf(rec *core.Record) Permissions {
	p := Permissions{Calendar: "write", Contacts: "write"}
	getJSON(rec, "permissions", &p)
	return p
}

func scheduleOf(rec *core.Record) Schedule {
	s := Schedule{Every: "30m", During: "always"}
	getJSON(rec, "schedule", &s)
	return s
}

func knownOf(rec *core.Record) []Known {
	var k []Known
	getJSON(rec, "remotes", &k)
	return k
}

// collRow is a collection of a connector.
type collRow struct {
	ID       string `db:"id"`
	Owner    string `db:"owner"`
	Kind     string `db:"kind"`
	Name     string `db:"name"`
	Remote   string `db:"remote"`
	Source   string `db:"source"`
	Computed string `db:"computed"`
}

func (r *Registry) collections(connector string) ([]collRow, error) {
	var rows []collRow
	err := r.app.DB().NewQuery("SELECT id, owner, kind, name, remote, source, computed FROM dav_collections WHERE connector = {:c} ORDER BY `order`, id").
		Bind(dbx.Params{"c": connector}).All(&rows)
	if err != nil {
		return nil, fmt.Errorf("collections of %s: %w", connector, err)
	}
	return rows, nil
}

// zone is the household's display zone (UTC without one).
func (r *Registry) zone() *time.Location {
	var tz string
	if err := r.app.DB().NewQuery("SELECT timeZone FROM household LIMIT 1").Row(&tz); err == nil && tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			return l
		}
	}
	return time.UTC
}

func (r *Registry) setTime(rec *core.Record, field string, t time.Time) {
	if t.IsZero() {
		rec.Set(field, "")
		return
	}
	rec.Set(field, t.UTC().Format("2006-01-02 15:04:05.000Z"))
}

func (r *Registry) timeOf(rec *core.Record, field string) time.Time {
	return rec.GetDateTime(field).Time()
}

func rfc(t time.Time, loc *time.Location) string {
	if t.IsZero() {
		return ""
	}
	return t.In(loc).Format(time.RFC3339)
}

// sluggify makes a collection slug from a name; uniqueness is the caller's.
func sluggify(name string) string {
	var b strings.Builder
	dash := false
	for _, c := range strings.ToLower(name) {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b.WriteRune(c)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		s = "c-" + s
	}
	if len(s) > 30 {
		s = strings.Trim(s[:30], "-")
	}
	return s
}
