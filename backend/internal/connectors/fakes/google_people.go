// @file google_people.go
// @description The People API of the fake Google: people/me/connections with requestSyncToken and syncToken (pages, deleted contacts as metadata.deleted, 400 EXPIRED_SYNC_TOKEN), createContact, updateContact with the etag check and deleteContact.
// Used by: google.go.
package fakes

import (
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

type gPeople struct {
	people  map[string]map[string]any // resourceName -> person
	changed map[string]int
	seq     int
	epoch   int
	nextID  int
}

func newGPeople() *gPeople {
	p := &gPeople{people: map[string]map[string]any{}, changed: map[string]int{}, nextID: 100}
	p.put(map[string]any{"resourceName": "people/c1", "names": []any{map[string]any{"givenName": "Oma", "familyName": "Bakker", "displayName": "Oma Bakker"}},
		"emailAddresses": []any{map[string]any{"value": "oma@example.org", "type": "home"}}, "phoneNumbers": []any{map[string]any{"value": "+31 6 1234 5678", "type": "mobile"}},
		"birthdays": []any{map[string]any{"date": map[string]any{"year": 1950, "month": 11, "day": 14}}}})
	p.put(map[string]any{"resourceName": "people/c2", "names": []any{map[string]any{"givenName": "Piet", "familyName": "de Vries", "displayName": "Piet de Vries"}},
		"organizations": []any{map[string]any{"name": "De Vries Bouw", "title": "Foreman"}},
		"urls":          []any{map[string]any{"value": "https://devries.example", "type": "work"}}})
	p.put(map[string]any{"resourceName": "people/c3", "names": []any{map[string]any{"givenName": "Jet", "displayName": "Tante Jet"}},
		"addresses":   []any{map[string]any{"streetAddress": "Dorpsstraat 1", "city": "Utrecht", "postalCode": "3511 AA", "country": "Netherlands", "type": "home"}},
		"biographies": []any{map[string]any{"value": "Sends the best cards", "contentType": "TEXT_PLAIN"}}})
	return p
}

func (p *gPeople) put(person map[string]any) map[string]any {
	p.seq++
	rn, _ := person["resourceName"].(string)
	person["etag"] = "%etag-" + strconv.Itoa(p.seq) + "="
	if person["metadata"] == nil {
		person["metadata"] = map[string]any{"sources": []any{map[string]any{"type": "CONTACT", "id": strings.TrimPrefix(rn, "people/")}}}
	}
	p.people[rn] = person
	p.changed[rn] = p.seq
	return person
}

// ChangeContact edits a contact as if it were edited at Google (a shallow merge).
func (g *Google) ChangeContact(resourceName string, patch map[string]any) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if person := g.people.people[resourceName]; person != nil {
		for k, v := range patch {
			person[k] = v
		}
		g.people.put(person)
	}
}

// DeleteContact deletes a contact as if it were deleted at Google.
func (g *Google) DeleteContact(resourceName string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if person := g.people.people[resourceName]; person != nil {
		person["metadata"] = map[string]any{"deleted": true}
		g.people.put(person)
	}
}

// Contact returns a copy of a contact, nil when there is none (or it is deleted).
func (g *Google) Contact(resourceName string) map[string]any {
	g.mu.Lock()
	defer g.mu.Unlock()
	if person := g.people.people[resourceName]; person != nil && !deleted(person) {
		return cloneMap(person)
	}
	return nil
}

// ContactCount is the number of contacts that are not deleted.
func (g *Google) ContactCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := 0
	for _, p := range g.people.people {
		if !deleted(p) {
			n++
		}
	}
	return n
}

// ExpirePeopleSyncTokens makes every People sync token issued so far answer 400 EXPIRED_SYNC_TOKEN.
func (g *Google) ExpirePeopleSyncTokens() { g.mu.Lock(); g.people.epoch++; g.mu.Unlock() }

func deleted(p map[string]any) bool {
	m, _ := p["metadata"].(map[string]any)
	d, _ := m["deleted"].(bool)
	return d
}

func (g *Google) servePeople(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if r.Method == "POST" || r.Method == "PATCH" {
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		_ = json.Unmarshal(raw, &body)
		g.logWrite(r, body)
	} else if r.Method == "DELETE" {
		g.logWrite(r, nil)
	}
	p := r.URL.Path
	switch {
	case p == "/v1/people/me/connections" && r.Method == "GET":
		g.connections(w, r)
	case p == "/v1/people:createContact" && r.Method == "POST":
		g.people.nextID++
		body["resourceName"] = "people/c" + strconv.Itoa(g.people.nextID)
		writeJSON(w, http.StatusOK, g.people.put(body))
	case strings.HasSuffix(p, ":updateContact") && r.Method == "PATCH":
		rn := strings.TrimSuffix(strings.TrimPrefix(p, "/v1/"), ":updateContact")
		person := g.people.people[rn]
		if person == nil || deleted(person) {
			gError(w, http.StatusNotFound, "NOT_FOUND", "Requested entity was not found.", "")
			return
		}
		if body["etag"] != person["etag"] {
			gError(w, http.StatusBadRequest, "FAILED_PRECONDITION", "Request person.etag is different than the current person.etag. Clear local cache and get the latest person.", "")
			return
		}
		fields := strings.Split(r.URL.Query().Get("updatePersonFields"), ",")
		for _, f := range fields {
			if v, ok := body[f]; ok {
				person[f] = v
			} else {
				delete(person, f)
			}
		}
		writeJSON(w, http.StatusOK, g.people.put(person))
	case strings.HasSuffix(p, ":deleteContact") && r.Method == "DELETE":
		rn := strings.TrimSuffix(strings.TrimPrefix(p, "/v1/"), ":deleteContact")
		person := g.people.people[rn]
		if person == nil || deleted(person) {
			gError(w, http.StatusNotFound, "NOT_FOUND", "Requested entity was not found.", "")
			return
		}
		person["metadata"] = map[string]any{"deleted": true}
		g.people.put(person)
		writeJSON(w, http.StatusOK, map[string]any{})
	default:
		gError(w, http.StatusNotFound, "NOT_FOUND", "Not Found", "")
	}
}

func (g *Google) connections(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	since := 0
	token := q.Get("syncToken")
	if token != "" {
		ep, sq, ok := splitToken(token, "psync")
		if !ok || ep != g.people.epoch || sq > g.people.seq {
			gError(w, http.StatusBadRequest, "FAILED_PRECONDITION", "Sync token is expired. Clear local cache and retry call without the sync token.", "EXPIRED_SYNC_TOKEN")
			return
		}
		since = sq
	}
	names := make([]string, 0, len(g.people.people))
	for rn := range g.people.people {
		names = append(names, rn)
	}
	sort.Strings(names)
	var items []map[string]any
	for _, rn := range names {
		person := g.people.people[rn]
		switch {
		case token != "" && g.people.changed[rn] > since:
		case token == "" && !deleted(person):
		default:
			continue
		}
		items = append(items, person)
	}
	page, next := paginate(items, q.Get("pageToken"), g.PageSize)
	out := map[string]any{"connections": page, "totalItems": len(items)}
	if next != "" {
		out["nextPageToken"] = next
	} else if q.Get("requestSyncToken") == "true" {
		out["nextSyncToken"] = "psync-" + strconv.Itoa(g.people.epoch) + "-" + strconv.Itoa(g.people.seq)
	}
	writeJSON(w, http.StatusOK, out)
}
