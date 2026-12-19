// @file pull.go
// @description Pulling from Graph: calendarView delta over a window (1 year back, 2 years ahead) following nextLink to the deltaLink, changed items grouped by series, masters and exceptions read by id, and contacts delta. The cursor is the deltaLink.
// Used by: the framework (Provider.Pull).
//
// Graph's calendar delta lists occurrences; a changed item that belongs to a series (seriesMasterId) makes the whole series
// be read again (the master with `GET /me/events/{id}`, its exceptions with `/instances`) and mapped to one VCALENDAR. A
// series that is gone (404) becomes a deletion. A deletion tombstone carries only an id: one that is an object's remote id
// deletes it, others (an occurrence) are ignored, and the series' own change tells the rest.
package msgraph

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"time"

	"harbour/internal/connectors"
)

const (
	pageHeader = `outlook.timezone="UTC", odata.maxpagesize=100`
	maxPages   = 500
	windowBack = 365 * 24 * time.Hour
	windowFwd  = 2 * 365 * 24 * time.Hour
)

func (p *Provider) window(c *connectors.Conn) (string, string) {
	now := c.Now().UTC()
	return now.Add(-windowBack).Format("2006-01-02T15:04:05Z"), now.Add(windowFwd).Format("2006-01-02T15:04:05Z")
}

// deltaPages follows a delta query to its deltaLink and returns every item and the link.
func (p *Provider) deltaPages(ctx context.Context, c *connectors.Conn, start string) ([]obj, string, error) {
	var items []obj
	next := start
	for i := 0; i < maxPages; i++ {
		var page struct {
			Value []obj  `json:"value"`
			Next  string `json:"@odata.nextLink"`
			Delta string `json:"@odata.deltaLink"`
		}
		if err := p.getJSON(ctx, c, next, map[string]string{"Prefer": pageHeader}, &page); err != nil {
			return nil, "", err
		}
		items = append(items, page.Value...)
		switch {
		case page.Next != "":
			next = page.Next
		case page.Delta != "":
			return items, page.Delta, nil
		default:
			return nil, "", fmt.Errorf("%w: a delta answer without a link", connectors.ErrUnreachable)
		}
	}
	return nil, "", fmt.Errorf("%w: too many pages", connectors.ErrTooMany)
}

// Pull implements connectors.Provider.
func (p *Provider) Pull(ctx context.Context, c *connectors.Conn, r connectors.Remote, cursor string) (connectors.PullResult, error) {
	if r.Kind == "addressbook" {
		return p.pullContacts(ctx, c, cursor)
	}
	start := cursor
	if start == "" {
		from, to := p.window(c)
		start = "/me/calendars/" + url.PathEscape(r.ID) + "/calendarView/delta?" + url.Values{"startDateTime": {from}, "endDateTime": {to}}.Encode()
	}
	items, link, err := p.deltaPages(ctx, c, start)
	if err != nil {
		return connectors.PullResult{}, err
	}
	res := connectors.PullResult{Cursor: link, Full: cursor == "", Status: 200}
	series := map[string]bool{}
	singles := map[string]obj{}
	var order []string
	for _, it := range items {
		id := str(it["id"])
		if _, gone := it["@removed"]; gone {
			res.Changes = append(res.Changes, connectors.Change{RemoteID: id, Deleted: true})
			continue
		}
		key := str(it["seriesMasterId"])
		if key == "" && str(it["type"]) == "seriesMaster" {
			key = id
		}
		if key != "" {
			if !series[key] {
				series[key] = true
				order = append(order, key)
			}
			continue
		}
		if _, dup := singles[id]; !dup {
			order = append(order, id)
		}
		singles[id] = it
	}
	sort.Strings(order)
	from, to := p.window(c)
	for _, key := range order {
		ch, err := p.change(ctx, c, key, series[key], singles[key], [2]string{from, to})
		if err != nil {
			return connectors.PullResult{}, err
		}
		res.Changes = append(res.Changes, ch)
	}
	return res, nil
}

// change reads one changed object: a single event from the delta item, a series from Graph.
func (p *Provider) change(ctx context.Context, c *connectors.Conn, key string, isSeries bool, single obj, win [2]string) (connectors.Change, error) {
	if !isSeries {
		data, err := eventToICS(single, nil)
		if err != nil {
			return connectors.Change{}, fmt.Errorf("event %s: %w", key, err)
		}
		return connectors.Change{RemoteID: key, Version: str(single["@odata.etag"]), Data: data}, nil
	}
	master, excs, err := p.readSeries(ctx, c, key, win)
	if errors.Is(err, errNotFound) {
		return connectors.Change{RemoteID: key, Deleted: true}, nil
	}
	if err != nil {
		return connectors.Change{}, err
	}
	data, err := eventToICS(master, excs)
	if err != nil {
		return connectors.Change{}, fmt.Errorf("series %s: %w", key, err)
	}
	return connectors.Change{RemoteID: key, Version: versionOf(master, excs), Data: data}, nil
}

// readSeries reads a series master and its exceptions (cancelled ones included).
func (p *Provider) readSeries(ctx context.Context, c *connectors.Conn, id string, win [2]string) (obj, []obj, error) {
	hdr := map[string]string{"Prefer": `outlook.timezone="UTC"`}
	var master obj
	if err := p.getJSON(ctx, c, "/me/events/"+url.PathEscape(id), hdr, &master); err != nil {
		return nil, nil, err
	}
	if str(master["type"]) != "seriesMaster" {
		return master, nil, nil
	}
	all, err := p.instancesOf(ctx, c, id, win)
	if err != nil {
		return nil, nil, err
	}
	var excs []obj
	for _, x := range all {
		if str(x["type"]) == "exception" {
			excs = append(excs, x)
		}
	}
	return master, excs, nil
}

// instancesOf lists the occurrences and exceptions of a series in the window.
func (p *Provider) instancesOf(ctx context.Context, c *connectors.Conn, id string, win [2]string) ([]obj, error) {
	hdr := map[string]string{"Prefer": `outlook.timezone="UTC"`}
	var all []obj
	next := "/me/events/" + url.PathEscape(id) + "/instances?" + url.Values{"startDateTime": {win[0]}, "endDateTime": {win[1]}, "$top": {"250"}}.Encode()
	for i := 0; next != "" && i < maxPages; i++ {
		var page struct {
			Value []obj  `json:"value"`
			Next  string `json:"@odata.nextLink"`
		}
		if err := p.getJSON(ctx, c, next, hdr, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Value...)
		next = page.Next
	}
	return all, nil
}

func (p *Provider) pullContacts(ctx context.Context, c *connectors.Conn, cursor string) (connectors.PullResult, error) {
	start := cursor
	if start == "" {
		start = "/me/contacts/delta"
	}
	items, link, err := p.deltaPages(ctx, c, start)
	if err != nil {
		return connectors.PullResult{}, err
	}
	res := connectors.PullResult{Cursor: link, Full: cursor == "", Status: 200}
	for _, it := range items {
		id := str(it["id"])
		if _, gone := it["@removed"]; gone {
			res.Changes = append(res.Changes, connectors.Change{RemoteID: id, Deleted: true})
			continue
		}
		data, err := contactToVCard(it)
		if err != nil {
			return connectors.PullResult{}, err
		}
		res.Changes = append(res.Changes, connectors.Change{RemoteID: id, Version: str(it["@odata.etag"]), Data: data})
	}
	return res, nil
}
