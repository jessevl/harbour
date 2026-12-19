// @file calendar.go
// @description Reading a Google calendar: events.list with syncToken and pageToken (singleEvents=false, showDeleted=true), a full listing when the token is gone (410), changed instances grouped under their series, and a series read in full by its iCalUID when only part of it changed.
// Used by: provider.go (Pull), pushevent.go.
package google

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"

	"harbour/internal/connectors"
)

// maxPages stops a listing that never ends (250 events a page: a million events).
const maxPages = 4000

type eventsPage struct {
	Items         []obj  `json:"items"`
	NextPageToken string `json:"nextPageToken"`
	NextSyncToken string `json:"nextSyncToken"`
}

// listEvents follows the pages of one events.list query.
func (p *Provider) listEvents(ctx context.Context, c *connectors.Conn, calID string, q url.Values) ([]obj, string, error) {
	var items []obj
	for range maxPages {
		u, err := apiURL(calBase, "/calendars/"+url.PathEscape(calID)+"/events", q)
		if err != nil {
			return nil, "", err
		}
		var pg eventsPage
		if err := p.getJSON(ctx, c, u, &pg); err != nil {
			return nil, "", err
		}
		items = append(items, pg.Items...)
		if pg.NextPageToken == "" {
			return items, pg.NextSyncToken, nil
		}
		q.Set("pageToken", pg.NextPageToken)
	}
	return nil, "", connectors.ErrTooMany
}

type series struct {
	master obj
	excs   []obj
}

// pullEvents returns the series that changed since the cursor (a sync token); "" lists everything.
func (p *Provider) pullEvents(ctx context.Context, c *connectors.Conn, calID, cursor string) (connectors.PullResult, error) {
	q := url.Values{"singleEvents": {"false"}, "showDeleted": {"true"}, "maxResults": {strconv.Itoa(250)}}
	if cursor != "" {
		q.Set("syncToken", cursor)
	}
	items, next, err := p.listEvents(ctx, c, calID, q)
	if err != nil {
		return connectors.PullResult{}, err
	}
	groups := map[string]*series{}
	for _, it := range items {
		key := str(it["id"])
		if r := str(it["recurringEventId"]); r != "" {
			key = r
		}
		g := groups[key]
		if g == nil {
			g = &series{}
			groups[key] = g
		}
		if str(it["recurringEventId"]) != "" {
			g.excs = append(g.excs, it)
		} else {
			g.master = it
		}
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	res := connectors.PullResult{Cursor: next, Full: cursor == ""}
	for _, key := range keys {
		g := groups[key]
		if cursor == "" && g.master == nil {
			continue // an instance whose series is not in the listing
		}
		if cursor != "" {
			if g, err = p.completeSeries(ctx, c, calID, key, g); err != nil {
				return connectors.PullResult{}, err
			}
		}
		if g == nil || g.master == nil || str(g.master["status"]) == "cancelled" {
			res.Changes = append(res.Changes, connectors.Change{RemoteID: key, Deleted: true})
			continue
		}
		data, err := eventToICS(g.master, g.excs)
		if err != nil {
			continue // an event Harbour cannot read is left out, not the whole check
		}
		res.Changes = append(res.Changes, connectors.Change{RemoteID: key, Version: versionOf(g.master, g.excs), Data: data})
	}
	return res, nil
}

// completeSeries reads the parts of a changed series the sync did not bring: the master when only an instance changed, and every
// instance when the master changed. A series that is gone answers nil.
func (p *Provider) completeSeries(ctx context.Context, c *connectors.Conn, calID, key string, g *series) (*series, error) {
	master := g.master
	if master == nil {
		var err error
		if master, err = p.getEvent(ctx, c, calID, key); err != nil {
			return nil, err
		}
		if master == nil {
			return nil, nil
		}
	}
	if len(asList(master["recurrence"])) == 0 && len(g.excs) == 0 {
		return &series{master: master}, nil
	}
	return p.readSeries(ctx, c, calID, master)
}

// readSeries reads a master with all its instances (cancelled ones too) through its iCalUID.
func (p *Provider) readSeries(ctx context.Context, c *connectors.Conn, calID string, master obj) (*series, error) {
	out := &series{master: master}
	if len(asList(master["recurrence"])) == 0 || str(master["iCalUID"]) == "" {
		return out, nil
	}
	items, _, err := p.listEvents(ctx, c, calID, url.Values{"iCalUID": {str(master["iCalUID"])}, "showDeleted": {"true"}, "singleEvents": {"false"}})
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if str(it["recurringEventId"]) == str(master["id"]) {
			out.excs = append(out.excs, it)
		}
	}
	return out, nil
}

// getEvent reads one event; a missing one answers nil.
func (p *Provider) getEvent(ctx context.Context, c *connectors.Conn, calID, id string) (obj, error) {
	u, err := apiURL(calBase, "/calendars/"+url.PathEscape(calID)+"/events/"+url.PathEscape(id), nil)
	if err != nil {
		return nil, err
	}
	rep, err := p.call(ctx, c, "GET", u, nil, nil, 404, 410)
	if err != nil {
		return nil, err
	}
	if rep.Status != 200 {
		return nil, nil
	}
	var ev obj
	if err := json.Unmarshal(rep.Body, &ev); err != nil {
		return nil, fmt.Errorf("google sent something that is not JSON")
	}
	return ev, nil
}
