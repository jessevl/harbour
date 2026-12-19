// @file cards.go
// @description The sender lookup of classification: which card in the Family book an address belongs to (an organisation, a member of a home, who it knows the household through). StoreCards reads the Family book's live cards from `dav_objects`; tests plug in a map.
// Used by: thread.go (tray and children of a thread), service wiring (Deps.Cards, default NewStoreCards).
//
// Mail is not per-viewer, and the Family book is the household's own, so the lookup is not filtered by a viewer. It
// reads the cards' stored vCard text (the truth) and keeps the result for half a minute, because one sync batch
// classifies hundreds of messages.
package mail

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Cards finds the Family-book card of a sender.
type Cards interface {
	// Sender returns the card of an address, or nil when the Family book has none.
	Sender(ctx context.Context, address string) *SenderCard
}

// MapCards is a Cards over a map from lower-case address to card.
type MapCards map[string]*SenderCard

// Sender implements Cards.
func (m MapCards) Sender(_ context.Context, address string) *SenderCard {
	return m[strings.ToLower(strings.TrimSpace(address))]
}

// StoreCards reads the Family book from the store's tables.
type StoreCards struct {
	app core.App

	mu    sync.Mutex
	at    time.Time
	cache map[string]*SenderCard
}

// NewStoreCards returns the lookup over the app's Family book.
func NewStoreCards(app core.App) *StoreCards { return &StoreCards{app: app} }

var (
	emailLineRe = regexp.MustCompile(`(?im)^(?:item\d+\.)?EMAIL[^:\r\n]*:\s*([^\s\r\n]+)\s*$`)
	knowsViaRe  = regexp.MustCompile(`(?im)^X-HARBOUR-KNOWS-VIA[^:\r\n]*?X-PERSON=([^;:\r\n]+)`)
	photoRe     = regexp.MustCompile(`(?im)^(?:item\d+\.)?PHOTO[;:]`)
	remotePhoto = regexp.MustCompile(`(?im)^(?:item\d+\.)?PHOTO[^:\r\n]*:\s*https?:`)
)

const cardsTTL = 30 * time.Second

// Sender implements Cards.
func (c *StoreCards) Sender(_ context.Context, address string) *SenderCard {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cache == nil || time.Since(c.at) > cardsTTL {
		c.cache = c.load()
		c.at = time.Now()
	}
	return c.cache[strings.ToLower(strings.TrimSpace(address))]
}

type cardRow struct {
	ID      string `db:"id"`
	UID     string `db:"uid"`
	Data    string `db:"data"`
	Kind    string `db:"kind"`
	Members string `db:"members"`
	Folder  string `db:"folder"`
}

// load builds the address table from the Family book. A card that is a member of a home also knows the household
// through whoever the home does.
func (c *StoreCards) load() map[string]*SenderCard {
	var rows []cardRow
	err := c.app.DB().NewQuery(`SELECT o.id, o.uid, o.data, o.kind, COALESCE(o.members, '[]') AS members, COALESCE(f.name, '') AS folder
		FROM dav_objects o
		JOIN dav_collections col ON col.id = o.collection
		LEFT JOIN contact_folders f ON f.id = o.folder
		WHERE col.kind = 'addressbook' AND col.owner = '' AND o.component = 'VCARD' AND o.deletedAt = ''`).All(&rows)
	if err != nil {
		return map[string]*SenderCard{}
	}
	homeVia := map[string][]string{} // member uid -> people their homes know us through
	for _, r := range rows {
		if r.Kind != "group" {
			continue
		}
		var members []string
		_ = json.Unmarshal([]byte(r.Members), &members)
		via := knowsVia(r.Data)
		for _, m := range members {
			homeVia[m] = append(homeVia[m], via...)
		}
	}
	out := map[string]*SenderCard{}
	for _, r := range rows {
		if r.Kind == "group" {
			continue
		}
		card := &SenderCard{UID: r.UID, Org: r.Kind == "org", Folder: r.Folder, KnowsVia: knowsVia(r.Data)}
		if photoRe.MatchString(r.Data) && !remotePhoto.MatchString(r.Data) {
			card.Photo = r.ID
		}
		if via, ok := homeVia[r.UID]; ok {
			card.Member = true
			card.KnowsVia = appendUnique(card.KnowsVia, via...)
		}
		for _, m := range emailLineRe.FindAllStringSubmatch(r.Data, -1) {
			if _, taken := out[strings.ToLower(m[1])]; !taken {
				out[strings.ToLower(m[1])] = card
			}
		}
	}
	return out
}

func knowsVia(data string) []string {
	var out []string
	for _, m := range knowsViaRe.FindAllStringSubmatch(data, -1) {
		out = appendUnique(out, strings.Trim(strings.TrimSpace(m[1]), `"`))
	}
	return out
}

func appendUnique(list []string, add ...string) []string {
	for _, a := range add {
		found := false
		for _, l := range list {
			if l == a {
				found = true
				break
			}
		}
		if !found && a != "" {
			list = append(list, a)
		}
	}
	return list
}
