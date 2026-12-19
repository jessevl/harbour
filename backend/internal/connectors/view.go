// @file view.go
// @description The JSON shapes of docs/api/connectors.md: a connector in full and in the short form other adults see, its collections, the check history and the buoy's source list.
// Used by: routes.go.
//
// Nothing here carries event or contact data, only counts and names; sealed tokens and feed links never appear (the
// feed shows as its host and last path segment).
package connectors

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// CollectionView is one of a connector's calendars or books.
type CollectionView struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	RemoteName string `json:"remoteName"`
	Selected   bool   `json:"selected"`
	Reachable  bool   `json:"reachable"`
	// Gone: the provider no longer lists it; its copy stays until the owner removes it (selected: false).
	Gone  bool `json:"gone"`
	Count int  `json:"count"`
}

// View is a connector in full (its owner's form).
type View struct {
	ID           string           `json:"id"`
	User         string           `json:"user"`
	Provider     string           `json:"provider"`
	Account      string           `json:"account"`
	Label        string           `json:"label"`
	State        string           `json:"state"`
	StateWords   string           `json:"stateWords"`
	Since        string           `json:"since"`
	LastSyncAt   string           `json:"lastSyncAt"`
	LastChangeAt string           `json:"lastChangeAt"`
	Permissions  Permissions      `json:"permissions"`
	CopyMode     string           `json:"copyMode"`
	NewEventsTo  string           `json:"newEventsTo"`
	FamilyLevel  string           `json:"familyLevel"`
	Schedule     Schedule         `json:"schedule"`
	Collections  []CollectionView `json:"collections"`
	MailAccount  string           `json:"mailAccount"`
	Moving       *Moving          `json:"moving"`
	Feed         *FeedView        `json:"feed,omitempty"`
}

// ShortView is what other adults see of a connector.
type ShortView struct {
	ID          string      `json:"id"`
	User        string      `json:"user"`
	Provider    string      `json:"provider"`
	Label       string      `json:"label"`
	State       string      `json:"state"`
	StateWords  string      `json:"stateWords"`
	Permissions Permissions `json:"permissions"`
	// For is "family" or "me" for an ICS feed and empty for any other connector.
	For string `json:"for,omitempty"`
}

// stateOf is the state clients see: a check that is running reads `syncing`.
func (r *Registry) stateOf(rec *core.Record) string {
	st := rec.GetString("state")
	if st == "" {
		st = "connecting"
	}
	if st == "ok" && r.isRunning(rec.Id) {
		return "syncing"
	}
	return st
}

// Short returns the short form.
func (r *Registry) Short(rec *core.Record) ShortView {
	return ShortView{ID: rec.Id, User: rec.GetString("user"), Provider: rec.GetString("provider"), Label: rec.GetString("label"),
		State: r.stateOf(rec), StateWords: rec.GetString("stateWords"), Permissions: r.permsWithMail(rec), For: r.feedFor(rec)}
}

// feedFor is "family" or "me" for an ICS feed and empty for any other connector.
func (r *Registry) feedFor(rec *core.Record) string {
	if rec.GetString("provider") != "ics" {
		return ""
	}
	if r.isFamilyFeed(rec) {
		return "family"
	}
	return "me"
}

func (r *Registry) mailAccountOf(id string) string {
	var acc string
	_ = r.app.DB().NewQuery("SELECT id FROM mail_accounts WHERE connector = {:c} LIMIT 1").Bind(dbx.Params{"c": id}).Row(&acc)
	return acc
}

func (r *Registry) permsWithMail(rec *core.Record) Permissions {
	p := permissionsOf(rec)
	p.Mail = r.mailAccountOf(rec.Id) != ""
	return p
}

// familyLevel is the level the family's adults see these calendars at: the rule for role:adult on the first calendar.
func (r *Registry) familyLevel(ctx context.Context, colls []collRow) string {
	for _, c := range colls {
		if c.Kind != "calendar" {
			continue
		}
		rules, err := r.vis.Rules(ctx, c.ID)
		if err != nil {
			break
		}
		for _, rule := range rules {
			if rule.Viewer == "role:adult" {
				return rule.Level.String()
			}
		}
		break
	}
	return "titles"
}

// Full returns the connector in full.
func (r *Registry) Full(ctx context.Context, rec *core.Record) (View, error) {
	loc := r.zone()
	colls, err := r.collections(rec.Id)
	if err != nil {
		return View{}, err
	}
	live := rec.GetString("copyMode") == "live"
	byRemote := map[string]collRow{}
	for _, c := range colls {
		byRemote[c.Remote] = c
	}
	views := []CollectionView{}
	for _, k := range knownOf(rec) {
		cv := CollectionView{ID: "remote:" + k.ID, Kind: k.Kind, Name: k.Name, RemoteName: k.Name, Reachable: !k.Gone, Gone: k.Gone}
		if c, ok := byRemote[k.ID]; ok {
			cv.ID, cv.Name, cv.Selected = c.ID, c.Name, true
			if live {
				cv.Count, cv.Reachable = r.live.Count(c.ID), r.live.Reachable(c.ID) && !k.Gone
			} else {
				cv.Count = r.countLive(c.ID)
			}
		}
		views = append(views, cv)
	}
	v := View{
		ID: rec.Id, User: rec.GetString("user"), Provider: rec.GetString("provider"), Account: shortAccount(rec.GetString("account")), Label: rec.GetString("label"),
		State: r.stateOf(rec), StateWords: rec.GetString("stateWords"),
		Since: rfc(r.timeOf(rec, "since"), loc), LastSyncAt: rfc(r.timeOf(rec, "lastSyncAt"), loc), LastChangeAt: rfc(r.timeOf(rec, "lastChangeAt"), loc),
		Permissions: r.permsWithMail(rec), CopyMode: orDefault(rec.GetString("copyMode"), "copy"), NewEventsTo: orDefault(rec.GetString("newEventsTo"), "family"),
		FamilyLevel: r.familyLevel(ctx, colls), Schedule: scheduleOf(rec), Collections: views, Moving: r.movingOf(rec.Id), Feed: feedView(r.app, rec, loc),
	}
	v.MailAccount = r.mailAccountOf(rec.Id)
	return v, nil
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// HistoryEntry is one check.
type HistoryEntry struct {
	At      string `json:"at"`
	Result  string `json:"result"`
	Status  int    `json:"status"`
	Changes struct {
		Added   int `json:"added"`
		Changed int `json:"changed"`
		Removed int `json:"removed"`
	} `json:"changes"`
	Error string `json:"error"`
	Note  string `json:"note"`
}

// History returns the last 50 checks, newest first.
func (r *Registry) History(id string) ([]HistoryEntry, error) {
	var rows []struct {
		At      string `db:"at"`
		Result  string `db:"result"`
		Status  int    `db:"status"`
		Added   int    `db:"added"`
		Changed int    `db:"changed"`
		Removed int    `db:"removed"`
		Error   string `db:"error"`
		Note    string `db:"note"`
	}
	if err := r.app.DB().NewQuery("SELECT at, result, status, added, changed, removed, error, note FROM connector_log WHERE connector = {:c} ORDER BY at DESC LIMIT 50").
		Bind(dbx.Params{"c": id}).All(&rows); err != nil {
		return nil, err
	}
	loc := r.zone()
	out := make([]HistoryEntry, 0, len(rows))
	for _, x := range rows {
		e := HistoryEntry{Result: x.Result, Status: x.Status, Error: x.Error, Note: x.Note}
		if t, err := time.Parse("2006-01-02 15:04:05.000000Z", x.At); err == nil {
			e.At = t.In(loc).Format(time.RFC3339)
		}
		e.Changes.Added, e.Changes.Changed, e.Changes.Removed = x.Added, x.Changed, x.Removed
		out = append(out, e)
	}
	return out, nil
}

// Source is one entry of the buoy's list.
type Source struct {
	ID     string  `json:"id"`
	Kind   string  `json:"kind"`
	Label  string  `json:"label"`
	State  string  `json:"state"`
	Words  string  `json:"words"`
	Since  string  `json:"since"`
	Action *string `json:"action"`
}

func action(s string) *string { return &s }

// Sources is what the buoy shows for a person: their own connectors and mail accounts, and for adults the family-space
// feeds (a school's closed days). The words are made here so every screen says the same.
func (r *Registry) Sources(ctx context.Context, user *core.Record) ([]Source, error) {
	loc := r.zone()
	out := []Source{}
	var ids []string
	q := "SELECT id FROM connectors WHERE user = {:u} ORDER BY created"
	if err := r.app.DB().NewQuery(q).Bind(dbx.Params{"u": user.Id}).Column(&ids); err != nil {
		return nil, err
	}
	if user.GetString("role") == "adult" {
		var fam []string
		if err := r.app.DB().NewQuery("SELECT DISTINCT c.id FROM connectors c JOIN dav_collections d ON d.connector = c.id WHERE d.owner = '' AND c.user != {:u}").
			Bind(dbx.Params{"u": user.Id}).Column(&fam); err != nil {
			return nil, err
		}
		ids = append(ids, fam...)
	}
	for _, id := range ids {
		rec, err := r.load(id)
		if err != nil {
			continue
		}
		s := Source{ID: id, Kind: "connector", Label: rec.GetString("label"), State: r.stateOf(rec), Words: rec.GetString("stateWords"), Since: rfc(r.timeOf(rec, "since"), loc)}
		switch s.State {
		case "revoked":
			s.Action = action("reconnect")
		case "failing":
			s.Action = action("open")
		}
		out = append(out, s)
	}
	var accs []struct {
		ID, Address, Name, State, Error string
	}
	rows, err := r.app.DB().NewQuery("SELECT id, address, COALESCE(name, '') AS name, COALESCE(state, '') AS state FROM mail_accounts WHERE owner = {:u} ORDER BY created").Bind(dbx.Params{"u": user.Id}).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a struct{ ID, Address, Name, State, Error string }
		if err := rows.Scan(&a.ID, &a.Address, &a.Name, &a.State); err != nil {
			return nil, err
		}
		accs = append(accs, a)
	}
	for _, a := range accs {
		if a.State == "disconnected" {
			continue
		}
		s := Source{ID: a.ID, Kind: "mail", Label: a.Address, State: a.State}
		switch a.State {
		case "reconnect":
			s.Words, s.Action = a.Address+" needs you to sign in again", action("reconnect")
		case "failing":
			s.Words, s.Action = a.Address+" not reachable", action("open")
		}
		out = append(out, s)
	}
	return out, nil
}
