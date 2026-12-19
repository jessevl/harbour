// @file microsoft_contacts.go
// @description The fake Graph's contact side: contacts delta (pages, delta link, tombstones, 410 for an expired token) and create, update (If-Match, 412) and delete.
// Used by: microsoft.go (routes).
package fakes

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func (c *msContact) render() map[string]any {
	out := map[string]any{"@odata.etag": c.Etag, "id": c.ID}
	for k, v := range c.Fields {
		out[k] = v
	}
	return out
}

func (m *Microsoft) contactDelta(w http.ResponseWriter, r *http.Request) {
	d, q := m.data, r.URL.Query()
	since, offset, startVer := -1, 0, d.ver
	if tok := q.Get("$deltatoken"); tok != "" {
		n, err := strconv.Atoi(strings.TrimPrefix(tok, "d"))
		if err != nil || n < d.floor {
			graphError(w, http.StatusGone, "syncStateNotFound", "The sync state generated is not found. The sync state is either too old or is not valid.")
			return
		}
		since = n
	}
	if sk := q.Get("$skiptoken"); sk != "" {
		parts := strings.SplitN(strings.TrimPrefix(sk, "s"), "_", 2)
		offset, _ = strconv.Atoi(parts[0])
		if len(parts) == 2 {
			startVer, _ = strconv.Atoi(parts[1])
		}
	}
	var items []any
	for _, id := range sortedKeys(d.contacts) {
		if c := d.contacts[id]; since < 0 || c.Ver > since {
			items = append(items, c.render())
		}
	}
	if since >= 0 {
		for _, t := range d.tombs {
			if t.Ver > since && t.Kind == "contact" {
				items = append(items, map[string]any{"id": t.ID, "@removed": map[string]any{"reason": "deleted"}})
			}
		}
	}
	page := 100
	if p := strings.TrimPrefix(r.Header.Get("Prefer"), "odata.maxpagesize="); p != r.Header.Get("Prefer") {
		if n, err := strconv.Atoi(strings.Split(p, ",")[0]); err == nil && n > 0 {
			page = n
		}
	}
	offset = min(offset, len(items))
	end := min(offset+page, len(items))
	out := map[string]any{"@odata.context": graphBase + "/$metadata#Collection(contact)", "value": items[offset:end]}
	base := graphBase + "/me/contacts/delta"
	if end < len(items) {
		v := url.Values{"$skiptoken": {fmt.Sprintf("s%d_%d", end, startVer)}}
		if since >= 0 {
			v.Set("$deltatoken", q.Get("$deltatoken"))
		}
		out["@odata.nextLink"] = base + "?" + v.Encode()
	} else {
		out["@odata.deltaLink"] = base + "?$deltatoken=d" + strconv.Itoa(startVer)
	}
	writeJSON(w, http.StatusOK, out)
}

func (m *Microsoft) createContact(w http.ResponseWriter, r *http.Request) {
	b, ok := readBody(r)
	if !ok {
		graphError(w, http.StatusBadRequest, "BadRequest", "Invalid JSON.")
		return
	}
	m.logWrite(r, b)
	m.data.counter++
	c := &msContact{ID: fmt.Sprintf("ct-new-%04d", m.data.counter), Fields: b}
	m.data.putContact(c)
	writeJSON(w, http.StatusCreated, c.render())
}

func (m *Microsoft) patchContact(w http.ResponseWriter, r *http.Request) {
	b, ok := readBody(r)
	if !ok {
		graphError(w, http.StatusBadRequest, "BadRequest", "Invalid JSON.")
		return
	}
	m.logWrite(r, b)
	c := m.data.contacts[r.PathValue("id")]
	switch {
	case c == nil:
		graphError(w, http.StatusNotFound, "ErrorItemNotFound", "The specified object was not found in the store.")
		return
	case r.Header.Get("If-Match") != "" && r.Header.Get("If-Match") != c.Etag:
		graphError(w, http.StatusPreconditionFailed, "ErrorIrresolvableConflict", "The specified object was changed since it was read.")
		return
	}
	for k, v := range b {
		c.Fields[k] = v
	}
	m.data.putContact(c)
	writeJSON(w, http.StatusOK, c.render())
}

func (m *Microsoft) deleteContact(w http.ResponseWriter, r *http.Request) {
	m.logWrite(r, nil)
	id := r.PathValue("id")
	c := m.data.contacts[id]
	switch {
	case c == nil:
		graphError(w, http.StatusNotFound, "ErrorItemNotFound", "The specified object was not found in the store.")
		return
	case r.Header.Get("If-Match") != "" && r.Header.Get("If-Match") != c.Etag:
		graphError(w, http.StatusPreconditionFailed, "ErrorIrresolvableConflict", "The specified object was changed since it was read.")
		return
	}
	delete(m.data.contacts, id)
	m.data.tombs = append(m.data.tombs, msTomb{ID: id, Kind: "contact", Ver: m.data.tick()})
	w.WriteHeader(http.StatusNoContent)
}
