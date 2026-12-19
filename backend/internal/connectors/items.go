// @file items.go
// @description The side tables of a connected collection: connector_items (an object's remote id, version and the ETag Harbour last synced) and connector_cursors (the pull cursor and the push mark), with hrefs for new objects.
// Used by: sync.go, live.go, move.go, disconnect.go.
//
// Remote ids, versions and cursors live here and never in the stored text. Queries use bound parameters on the
// primary key or the unique (collection, remoteId) index; migrations_test asserts the plans.
package connectors

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"

	"ganigeorgiev.com/pocketbase/dbx"
)

type item struct {
	Collection string `db:"collection"`
	Href       string `db:"href"`
	Connector  string `db:"connector"`
	RemoteID   string `db:"remoteId"`
	Version    string `db:"version"`
	LocalEtag  string `db:"localEtag"`
}

var safeID = regexp.MustCompile(`^[A-Za-z0-9._=-]{1,120}$`)

// hrefFor is the href of a new object: the remote id when it is safe in a URL, else a hash of it.
func hrefFor(remoteID, kind string) string {
	ext := ".ics"
	if kind == "addressbook" {
		ext = ".vcf"
	}
	if safeID.MatchString(remoteID) {
		return remoteID + ext
	}
	sum := sha256.Sum256([]byte(remoteID))
	return hex.EncodeToString(sum[:16]) + ext
}

func (r *Registry) itemByRemote(collection, remoteID string) (*item, error) {
	var it item
	err := r.app.DB().NewQuery("SELECT collection, href, connector, remoteId, version, localEtag FROM connector_items WHERE collection = {:c} AND remoteId = {:r}").
		Bind(dbx.Params{"c": collection, "r": remoteID}).One(&it)
	return itemOrNil(&it, err)
}

func (r *Registry) itemByHref(collection, href string) (*item, error) {
	var it item
	err := r.app.DB().NewQuery("SELECT collection, href, connector, remoteId, version, localEtag FROM connector_items WHERE collection = {:c} AND href = {:h}").
		Bind(dbx.Params{"c": collection, "h": href}).One(&it)
	return itemOrNil(&it, err)
}

func itemOrNil(it *item, err error) (*item, error) {
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read connector item: %w", err)
	}
	return it, nil
}

func (r *Registry) items(collection string) ([]item, error) {
	var out []item
	err := r.app.DB().NewQuery("SELECT collection, href, connector, remoteId, version, localEtag FROM connector_items WHERE collection = {:c}").
		Bind(dbx.Params{"c": collection}).All(&out)
	if err != nil {
		return nil, fmt.Errorf("list connector items: %w", err)
	}
	return out, nil
}

func (r *Registry) saveItem(it item) error {
	_, err := r.app.DB().NewQuery("INSERT INTO connector_items (collection, href, connector, remoteId, version, localEtag) VALUES ({:c}, {:h}, {:k}, {:r}, {:v}, {:e}) " +
		"ON CONFLICT (collection, href) DO UPDATE SET remoteId = {:r}, version = {:v}, localEtag = {:e}").
		Bind(dbx.Params{"c": it.Collection, "h": it.Href, "k": it.Connector, "r": it.RemoteID, "v": it.Version, "e": it.LocalEtag}).Execute()
	if err != nil {
		return fmt.Errorf("save connector item: %w", err)
	}
	return nil
}

func (r *Registry) dropItem(collection, href string) {
	_, _ = r.app.DB().NewQuery("DELETE FROM connector_items WHERE collection = {:c} AND href = {:h}").Bind(dbx.Params{"c": collection, "h": href}).Execute()
}

type cursor struct {
	Cursor       string
	PushedModseq int64
}

func (r *Registry) cursorOf(collection string) cursor {
	var row struct {
		Cursor       string `db:"cursor"`
		PushedModseq int64  `db:"pushedModseq"`
	}
	if err := r.app.DB().NewQuery("SELECT cursor, pushedModseq FROM connector_cursors WHERE collection = {:c}").Bind(dbx.Params{"c": collection}).One(&row); err != nil {
		return cursor{}
	}
	return cursor{Cursor: row.Cursor, PushedModseq: row.PushedModseq}
}

func (r *Registry) saveCursor(collection, connector string, c cursor, full bool) error {
	fullAt := ""
	if full {
		fullAt = r.Now().UTC().Format("2006-01-02 15:04:05.000Z")
	}
	_, err := r.app.DB().NewQuery("INSERT INTO connector_cursors (collection, connector, cursor, pushedModseq, fullAt) VALUES ({:c}, {:k}, {:cur}, {:m}, {:f}) " +
		"ON CONFLICT (collection) DO UPDATE SET cursor = {:cur}, pushedModseq = {:m}, fullAt = CASE WHEN {:f} = '' THEN fullAt ELSE {:f} END").
		Bind(dbx.Params{"c": collection, "k": connector, "cur": c.Cursor, "m": c.PushedModseq, "f": fullAt}).Execute()
	if err != nil {
		return fmt.Errorf("save connector cursor: %w", err)
	}
	return nil
}

// forget removes the side rows of a collection (it is deleted, or no longer connected).
func (r *Registry) forget(collection string) {
	for _, q := range []string{"DELETE FROM connector_items WHERE collection = {:c}", "DELETE FROM connector_cursors WHERE collection = {:c}"} {
		_, _ = r.app.DB().NewQuery(q).Bind(dbx.Params{"c": collection}).Execute()
	}
}
