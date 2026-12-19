// @file sync.go
// @description The sync loop: one check of a connector, per selected collection pull then push (provider wins conflicts), the cursor, the known remote collections, and the mapping of errors to states.
// Used by: jobs.go (connector-sync), routes.go (Check now), seed.
//
// Per collection (docs/api/connectors.md, Syncing both ways): pull everything changed at the provider since the cursor and
// store it with Via "connector" (X-HARBOUR lines carry over, an unchanged text writes nothing); then push every object
// changed in Harbour since the last push, skipping the ones the pull itself wrote (their ETag equals the one recorded in
// connector_items); then store the cursor and the push mark. An object changed on both sides keeps the provider's version.
package connectors

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/netguard"
)

// maxObjects is the most objects one collection may hold (connectors.md, Limits).
const maxObjects = 20000

// sourceFor is the dav_collections.source of a provider's collections.
func sourceFor(provider string) string {
	switch provider {
	case "microsoft":
		return "graph"
	case "ics", "google", "icloud", "caldav":
		return provider
	}
	return "local"
}

func (r *Registry) httpClient() *http.Client { return r.httpClientAllowing(nil) }

// httpClientAllowing is the client of a connection whose servers the admin allowed on the local network (LANHosts);
// no hosts is netguard's default, which refuses private addresses.
func (r *Registry) httpClientAllowing(hosts []string) *http.Client {
	if r.opts.Transport != nil {
		return &http.Client{Transport: r.opts.Transport, Timeout: 30 * time.Second}
	}
	return netguard.NewClient(netguard.Options{AllowHosts: hosts})
}

// LANHosts are the hosts of a CalDAV or CardDAV connection that may resolve to private addresses: the servers of
// a sign-in an admin allowed with `lan` (Tokens.Extra["lan"]); none otherwise.
func LANHosts(t *Tokens) []string {
	if t == nil || t.Extra["lan"] != "1" {
		return nil
	}
	var hosts []string
	for _, k := range []string{"caldav", "carddav"} {
		if u, err := url.Parse(t.Extra[k]); err == nil && u.Hostname() != "" {
			hosts = append(hosts, u.Hostname())
		}
	}
	return hosts
}

func (r *Registry) openConn(rec *core.Record) (*Conn, Provider, error) {
	p, ok := r.provider(rec.GetString("provider"))
	if !ok {
		return nil, nil, fmt.Errorf("connector %s: no provider %q", rec.Id, rec.GetString("provider"))
	}
	tok, err := r.open(rec)
	if err != nil {
		return nil, nil, err
	}
	return &Conn{ID: rec.Id, User: rec.GetString("user"), Provider: rec.GetString("provider"), Account: rec.GetString("account"),
		Tokens: tok, HTTP: r.httpClientAllowing(LANHosts(tok)), Now: r.Now}, p, nil
}

// setRunning marks a check as running and tells the owner's buoy it is bobbing.
func (r *Registry) setRunning(rec *core.Record, on bool) {
	r.mu.Lock()
	r.running[rec.Id] = on
	r.mu.Unlock()
	if rec.GetString("state") == "ok" {
		r.publish(rec, false)
	}
}

func (r *Registry) isRunning(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[id]
}

func (r *Registry) enterPull(collection string, delta int) {
	r.mu.Lock()
	r.pulling[collection] += delta
	r.mu.Unlock()
}

func (r *Registry) isPulling(collection string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pulling[collection] > 0
}

// Sync checks a connector once: all its selected collections. Provider failures are recorded as the connector's state and
// returned. The next check is always scheduled (a revoked connector stops), whatever happened: a failure, a database
// error, a panic in a provider (recovered into a failed check) or a context that ran out.
func (r *Registry) Sync(ctx context.Context, id string) (st Stats, err error) {
	unlock := r.lock(id)
	defer unlock()
	rec, err := r.load(id)
	if errors.Is(err, ErrNoConnector) {
		return Stats{}, nil
	}
	if err != nil {
		r.retryLater(ctx, id)
		return Stats{}, err
	}
	if rec.GetString("state") == "revoked" {
		if rec.GetString("provider") != "ics" {
			return Stats{}, ErrRevoked
		}
		// A feed has no sign-in to renew: one an older version marked revoked (a 401 to 410) is checked as a failing one.
		rec.Set("state", "failing")
		rec.Set("stateWords", wordsLinkBroken(rec))
	}
	delay := scheduleOf(rec).interval()
	defer func() { r.reschedule(context.WithoutCancel(ctx), rec, delay) }()
	st, err = r.syncGuarded(ctx, rec)
	if err != nil {
		delay = r.fail(rec, err)
		return st, err
	}
	if err := r.succeed(rec, st); err != nil {
		return st, err
	}
	return st, nil
}

// syncGuarded runs one check with the buoy bobbing and turns a panic into an error, so the running mark is cleared and
// the check is recorded as failed instead of ending the connector's polling.
func (r *Registry) syncGuarded(ctx context.Context, rec *core.Record) (st Stats, err error) {
	r.setRunning(rec, true)
	defer r.setRunning(rec, false)
	defer func() {
		if p := recover(); p != nil {
			r.app.Logger().Error("connector check panicked", "connector", rec.Id, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
			err = fmt.Errorf("connector %s: the check stopped unexpectedly: %v", rec.Id, p)
		}
	}()
	return r.syncLocked(ctx, rec)
}

func (r *Registry) syncLocked(ctx context.Context, rec *core.Record) (Stats, error) {
	var st Stats
	conn, p, err := r.openConn(rec)
	if err != nil {
		return st, err
	}
	defer r.keepTokens(rec, conn)
	known := knownOf(rec)
	r.mu.Lock()
	n := r.runs[rec.Id]
	r.runs[rec.Id] = n + 1
	r.mu.Unlock()
	if rec.GetString("provider") != "ics" && (len(known) == 0 || n%6 == 0 || anyGone(known)) {
		note, err := r.refreshCollections(ctx, rec, conn, p)
		if err != nil {
			return st, err
		}
		st.add(Stats{Note: note})
		known = knownOf(rec)
	}
	gone := map[string]bool{}
	for _, k := range known {
		gone[k.ID] = k.Gone
	}
	colls, err := r.collections(rec.Id)
	if err != nil {
		return st, err
	}
	perms := permissionsOf(rec)
	var failed error
	for _, cr := range colls {
		if cr.Remote == "" || strings.HasPrefix(cr.Remote, "moved:") || gone[cr.Remote] {
			continue // a collection the provider no longer lists keeps its copy and is not synced (listing.go)
		}
		perm := perms.Calendar
		if cr.Kind == "addressbook" {
			perm = perms.Contacts
		}
		if perm == "none" {
			continue
		}
		var s Stats
		if rec.GetString("copyMode") == "live" {
			s, err = r.live.refresh(ctx, rec, conn, p, cr)
		} else {
			s, err = r.syncCollection(ctx, rec, conn, p, cr, perm == "write")
		}
		st.add(s)
		if err != nil {
			if connectorWide(err) {
				return st, err
			}
			// One collection's failure (too many objects, an answer Harbour cannot read) does not keep the others from syncing;
			// the check still counts as failed.
			r.app.Logger().Warn("connector: a collection failed", "connector", rec.Id, "collection", cr.ID, "error", errorCode(err))
			if failed == nil {
				failed = err
			}
		}
	}
	return st, failed
}

// connectorWide reports whether an error concerns the whole connector (the credentials, the provider being down or
// limiting, the check's own deadline), so that trying the next collection is pointless.
func connectorWide(err error) bool {
	var rl *RateLimitedError
	return errors.Is(err, ErrRevoked) || errors.Is(err, ErrUnreachable) || errors.As(err, &rl) ||
		errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// keepTokens stores the tokens again when a provider refreshed them.
func (r *Registry) keepTokens(rec *core.Record, conn *Conn) {
	if conn == nil || !conn.Tokens.Dirty() {
		return
	}
	cur, err := r.load(rec.Id)
	if err != nil {
		return
	}
	if err := r.seal(cur, conn.Tokens); err == nil {
		_ = r.app.Save(cur)
	}
}

// createCollection makes the Harbour collection of a selected remote one.
func (r *Registry) createCollection(ctx context.Context, rec *core.Record, k Known) (*calstore.Collection, error) {
	comp := "VEVENT"
	if k.Kind == "addressbook" {
		comp = "VCARD"
	}
	c := calstore.Collection{Owner: rec.GetString("user"), Kind: k.Kind, Component: comp, Name: k.Name, Hue: k.Hue, Order: 12,
		Source: sourceFor(rec.GetString("provider")), Connector: rec.Id, Remote: k.ID}
	if c.Hue == "" {
		c.Hue = "gray"
	}
	if rec.GetString("copyMode") == "live" {
		c.Source, c.Computed = "computed", calstore.RemoteKind
	}
	return r.newCollection(ctx, c)
}

// newCollection creates a collection under a slug made from its name, made unique with a number.
func (r *Registry) newCollection(ctx context.Context, c calstore.Collection) (*calstore.Collection, error) {
	base := sluggify(c.Name)
	for i := 1; i <= 50; i++ {
		c.Slug = base
		if i > 1 {
			c.Slug = fmt.Sprintf("%s-%d", base, i)
		}
		out, err := r.store.CreateCollection(ctx, c)
		if errors.Is(err, calstore.ErrExists) {
			continue
		}
		return out, err
	}
	return nil, fmt.Errorf("no free slug for %q", c.Name)
}

// dropCollection deletes a collection with its objects and its side rows.
func (r *Registry) dropCollection(ctx context.Context, id string) error {
	r.live.forget(id)
	if err := r.store.DeleteCollection(ctx, id); err != nil && !errors.Is(err, calstore.ErrNotFound) {
		return err
	}
	r.forget(id)
	return nil
}
