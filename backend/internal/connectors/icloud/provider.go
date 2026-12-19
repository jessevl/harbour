// @file provider.go
// @description The iCloud and CalDAV/CardDAV provider: lists the account's calendars (only those that hold events) and address books, pulls through sync-collection (or a ctag and an ETag listing on servers without it), and pushes with If-Match through Harbour's own DAV client. Objects are stored as the server sent them and sent back as Harbour stores them; there is no mapping.
// Used by: internal/server (wireConnectors), the icloud tests.
//
// One type serves two provider names: "icloud" (the Apple Account and an app-specific password, hosts fixed) and "caldav" (any
// server `discover` found, its two addresses kept in the tokens). A collection that holds tasks only (a Reminders list) is not
// offered; one that mixes events and tasks is offered for its events, and its tasks are skipped on pull and never pushed or
// deleted.
package icloud

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"harbour/internal/connectors"
	"harbour/internal/connectors/icloud/davclient"
)

// The addresses iCloud's two services start at; Apple moves the home sets to a pNN host from there.
const (
	CalDAVBase  = "https://caldav.icloud.com/"
	CardDAVBase = "https://contacts.icloud.com/"
)

// multigetBatch is how many hrefs one multiget asks for.
const multigetBatch = 100

// Provider is the "icloud" or the "caldav" provider.
type Provider struct{ name string }

// New returns the provider of a name: "icloud" or "caldav".
func New(name string) *Provider { return &Provider{name: name} }

// Name is the provider key.
func (p *Provider) Name() string { return p.name }

// Revoke: an app-specific password is removed by the person at Apple (or at the server); Harbour only forgets it.
func (*Provider) Revoke(context.Context, *connectors.Conn) (connectors.RevokeResult, error) {
	return connectors.ForgetOnly, nil
}

// client opens the DAV client of a connection.
func (p *Provider) client(c *connectors.Conn) *davclient.Client {
	user := c.Account
	if u := c.Tokens.Extra["user"]; u != "" {
		user = u
	}
	return &davclient.Client{HTTP: c.HTTP, User: user, Password: c.Tokens.Password}
}

// base returns the address a service starts at.
func (p *Provider) base(c *connectors.Conn, book bool) string {
	key, def := "caldav", CalDAVBase
	if book {
		key, def = "carddav", CardDAVBase
	}
	if v := c.Tokens.Extra[key]; v != "" {
		return v
	}
	if p.name == "icloud" {
		return def
	}
	return ""
}

// convert turns the client's errors into the framework's.
func convert(err error) error {
	var rl *davclient.RateLimitError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, davclient.ErrUnauthorized):
		return fmt.Errorf("%w: the server refused the password", connectors.ErrRevoked)
	case errors.As(err, &rl):
		return &connectors.RateLimitedError{After: rl.After}
	case errors.Is(err, davclient.ErrUnreachable):
		return fmt.Errorf("%w: %v", connectors.ErrUnreachable, err)
	case errors.Is(err, davclient.ErrPrecondition):
		return connectors.ErrPreconditionRemote
	case errors.Is(err, davclient.ErrTokenInvalid):
		return connectors.ErrCursorExpired
	}
	return err
}

// Collections lists the calendars and address books of the account. The first calendar (named Home when there is one) and the
// first book are the primary ones.
func (p *Provider) Collections(ctx context.Context, c *connectors.Conn) ([]connectors.Remote, error) {
	cl := p.client(c)
	var out []connectors.Remote
	for _, book := range []bool{false, true} {
		part := "calendar"
		if book {
			part = "contacts"
		}
		base := p.base(c, book)
		if base == "" || !connectors.Consented(c, part) {
			continue
		}
		colls, err := p.listCollections(ctx, cl, base, book)
		if err != nil {
			return nil, convert(err)
		}
		primary := primaryOf(colls)
		for i, col := range colls {
			if !book && !col.HasComponent("VEVENT") {
				continue // Reminders lists hold tasks only: not offered
			}
			kind, hue := "calendar", connectors.NearestHue(col.Color)
			if book {
				kind, hue = "addressbook", "gray"
			}
			out = append(out, connectors.Remote{ID: col.URL, Kind: kind, Name: col.Name, Hue: hue, Primary: i == primary})
		}
	}
	return out, nil
}

// listCollections walks principal, home and the home's collections.
func (p *Provider) listCollections(ctx context.Context, cl *davclient.Client, base string, book bool) ([]davclient.Collection, error) {
	principal, err := cl.Principal(ctx, base)
	if err != nil {
		return nil, err
	}
	home, err := cl.Home(ctx, principal, book)
	if err != nil {
		return nil, err
	}
	return cl.Collections(ctx, home, book)
}

// primaryOf is the index of the collection that is the primary one: "Home" for calendars, else the first that holds events.
func primaryOf(colls []davclient.Collection) int {
	first := -1
	for i, c := range colls {
		if !c.AddressBook && !c.HasComponent("VEVENT") {
			continue
		}
		if first < 0 {
			first = i
		}
		if strings.EqualFold(c.Name, "home") {
			return i
		}
	}
	return first
}

// etagCursor is the cursor of a server without sync-collection: its ctag and the ETag of every object last seen.
type etagCursor struct {
	CTag  string            `json:"c,omitempty"`
	ETags map[string]string `json:"e"`
}

// Pull returns what changed in a collection. The cursor is "sync:<token>" or "etag:<json>" (servers without sync-collection).
func (p *Provider) Pull(ctx context.Context, c *connectors.Conn, r connectors.Remote, cursor string) (connectors.PullResult, error) {
	cl := p.client(c)
	book := r.Kind == "addressbook"
	if cursor == "" || strings.HasPrefix(cursor, "sync:") {
		entries, next, err := cl.SyncCollection(ctx, r.ID, strings.TrimPrefix(cursor, "sync:"))
		switch {
		case errors.Is(err, davclient.ErrNoSync):
			return p.pullByETags(ctx, cl, r, "")
		case err != nil:
			return connectors.PullResult{}, convert(err)
		}
		changes, err := p.fetch(ctx, cl, r, entries, book)
		if err != nil {
			return connectors.PullResult{}, convert(err)
		}
		return connectors.PullResult{Changes: changes, Cursor: "sync:" + next, Full: cursor == ""}, nil
	}
	return p.pullByETags(ctx, cl, r, cursor)
}

// pullByETags is the fallback for a server without sync-collection: an unchanged ctag means nothing changed; otherwise the
// ETags are listed and compared with the ones last seen.
func (p *Provider) pullByETags(ctx context.Context, cl *davclient.Client, r connectors.Remote, cursor string) (connectors.PullResult, error) {
	prev := etagCursor{ETags: map[string]string{}}
	if raw, ok := strings.CutPrefix(cursor, "etag:"); ok {
		if err := json.Unmarshal([]byte(raw), &prev); err != nil || prev.ETags == nil {
			return connectors.PullResult{}, connectors.ErrCursorExpired
		}
	}
	if prev.CTag != "" {
		ctag, err := cl.CTag(ctx, r.ID)
		if err != nil {
			return connectors.PullResult{}, convert(err)
		}
		if ctag == prev.CTag {
			return connectors.PullResult{NotModified: true, Cursor: cursor}, nil
		}
	}
	entries, ctag, err := cl.Listing(ctx, r.ID)
	if err != nil {
		return connectors.PullResult{}, convert(err)
	}
	next := etagCursor{CTag: ctag, ETags: map[string]string{}}
	var todo []davclient.Entry
	for _, e := range entries {
		id := davclient.PathOf(e.Href)
		next.ETags[id] = e.ETag
		if prev.ETags[id] != e.ETag {
			todo = append(todo, e)
		}
	}
	for id := range prev.ETags {
		if _, ok := next.ETags[id]; !ok {
			todo = append(todo, davclient.Entry{Href: id, Deleted: true})
		}
	}
	changes, err := p.fetch(ctx, cl, r, todo, r.Kind == "addressbook")
	if err != nil {
		return connectors.PullResult{}, convert(err)
	}
	raw, _ := json.Marshal(next)
	return connectors.PullResult{Changes: changes, Cursor: "etag:" + string(raw), Full: cursor == ""}, nil
}

// fetch turns a list of entries into changes: deletions as they are, the rest read by multiget in batches. A calendar object
// without an event (a task in a mixed calendar) is left out.
func (p *Provider) fetch(ctx context.Context, cl *davclient.Client, r connectors.Remote, entries []davclient.Entry, book bool) ([]connectors.Change, error) {
	var out []connectors.Change
	var hrefs []string
	for _, e := range entries {
		if e.Deleted {
			out = append(out, connectors.Change{RemoteID: davclient.PathOf(e.Href), Deleted: true})
			continue
		}
		hrefs = append(hrefs, e.Href)
	}
	for len(hrefs) > 0 {
		n := min(multigetBatch, len(hrefs))
		objs, err := cl.Multiget(ctx, r.ID, hrefs[:n], book)
		if err != nil {
			return nil, err
		}
		hrefs = hrefs[n:]
		for _, o := range objs {
			if !book && !bytes.Contains(o.Data, []byte("BEGIN:VEVENT")) {
				continue
			}
			out = append(out, connectors.Change{RemoteID: davclient.PathOf(o.Href), Version: o.ETag, Data: o.Data})
		}
	}
	return out, nil
}

// Push sends one change: a create with If-None-Match, an update or delete with the version last seen as If-Match.
func (p *Provider) Push(ctx context.Context, c *connectors.Conn, r connectors.Remote, op connectors.PushOp) (string, string, error) {
	cl := p.client(c)
	book := r.Kind == "addressbook"
	coll, err := url.Parse(r.ID)
	if err != nil {
		return "", "", fmt.Errorf("unreadable collection address")
	}
	switch op.Kind {
	case "delete":
		return op.RemoteID, "", pushError(cl.Delete(ctx, at(coll, op.RemoteID), op.IfVersion))
	case "update":
		etag, err := cl.Put(ctx, at(coll, op.RemoteID), op.Data, op.IfVersion, book)
		return op.RemoteID, etag, pushError(err)
	}
	name, err := newName(book)
	if err != nil {
		return "", "", err
	}
	target := strings.TrimRight(r.ID, "/") + "/" + name
	etag, err := cl.Put(ctx, target, op.Data, "", book)
	return davclient.PathOf(target), etag, pushError(err)
}

// pushError is convert for a write: a 4xx the framework has no other meaning for (a 403 on a read-only calendar, a 400 or
// 409 for an object the server will not take) is a lasting refusal of that object, which the framework sets aside.
func pushError(err error) error {
	var se *davclient.StatusError
	if errors.As(err, &se) {
		if ref := connectors.Refused(se.Status, ""); ref != nil {
			return ref
		}
	}
	return convert(err)
}

// at is a path on the collection's server.
func at(coll *url.URL, path string) string {
	u := *coll
	u.RawPath, u.RawQuery = "", ""
	if p, err := url.PathUnescape(path); err == nil {
		u.Path, u.RawPath = p, path
	}
	return u.String()
}

func newName(book bool) (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("random name: %w", err)
	}
	ext := ".ics"
	if book {
		ext = ".vcf"
	}
	return hex.EncodeToString(b[:]) + ext, nil
}
