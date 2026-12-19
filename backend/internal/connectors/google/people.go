// @file people.go
// @description Reading and writing Google contacts: people/me/connections with requestSyncToken, syncToken and pages (a token that expired is EXPIRED_SYNC_TOKEN and lists in full), deleted contacts as tombstones, and createContact, updateContact (with the etag) and deleteContact.
// Used by: provider.go.
package google

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"harbour/internal/connectors"
)

// personFields is what the People API is asked for.
const personFields = "names,nicknames,emailAddresses,phoneNumbers,addresses,birthdays,organizations,biographies,urls,relations,events,imClients,userDefined,occupations,interests,locations,externalIds,sipAddresses,fileAses,miscKeywords,metadata"

type connectionsPage struct {
	Connections   []obj  `json:"connections"`
	NextPageToken string `json:"nextPageToken"`
	NextSyncToken string `json:"nextSyncToken"`
}

func decode(body []byte) (obj, error) {
	var o obj
	if err := json.Unmarshal(body, &o); err != nil {
		return nil, fmt.Errorf("google sent something that is not JSON")
	}
	return o, nil
}

func (p *Provider) pullContacts(ctx context.Context, c *connectors.Conn, cursor string) (connectors.PullResult, error) {
	q := url.Values{"personFields": {personFields}, "requestSyncToken": {"true"}, "pageSize": {"500"}}
	if cursor != "" {
		q.Set("syncToken", cursor)
	}
	res := connectors.PullResult{Full: cursor == ""}
	for range maxPages {
		u, err := apiURL(peopleBase, "/people/me/connections", q)
		if err != nil {
			return res, err
		}
		var pg connectionsPage
		if err := p.getJSON(ctx, c, u, &pg); err != nil {
			return connectors.PullResult{}, err
		}
		for _, person := range pg.Connections {
			rn := str(person["resourceName"])
			if rn == "" {
				continue
			}
			if m := sub(person, "metadata"); m["deleted"] == true {
				res.Changes = append(res.Changes, connectors.Change{RemoteID: rn, Deleted: true})
				continue
			}
			data, err := personToVCard(person)
			if err != nil {
				continue // a contact Harbour cannot read is left out, not the whole check
			}
			res.Changes = append(res.Changes, connectors.Change{RemoteID: rn, Version: str(person["etag"]), Data: data})
		}
		if pg.NextPageToken == "" {
			res.Cursor = pg.NextSyncToken
			return res, nil
		}
		q.Set("pageToken", pg.NextPageToken)
	}
	return connectors.PullResult{}, connectors.ErrTooMany
}

func (p *Provider) pushContact(ctx context.Context, c *connectors.Conn, op connectors.PushOp) (string, string, error) {
	if op.Kind == "delete" {
		u, err := apiURL(peopleBase, "/"+op.RemoteID+":deleteContact", nil)
		if err != nil {
			return "", "", err
		}
		_, err = p.call(ctx, c, http.MethodDelete, u, nil, nil, 404)
		return op.RemoteID, "", err
	}
	person, err := vcardToPerson(op.Data)
	if err != nil {
		return "", "", connectors.Unmappable(err)
	}
	if op.Kind == "create" {
		u, err := apiURL(peopleBase, "/people:createContact", url.Values{"personFields": {personFields}})
		if err != nil {
			return "", "", err
		}
		rep, err := p.call(ctx, c, http.MethodPost, u, nil, person)
		if err != nil {
			return "", "", err
		}
		made, err := decode(rep.Body)
		if err != nil {
			return "", "", err
		}
		return str(made["resourceName"]), str(made["etag"]), nil
	}
	person["etag"] = op.IfVersion
	fields := make([]string, 0, len(person))
	for k := range person {
		if k != "etag" {
			fields = append(fields, k)
		}
	}
	sort.Strings(fields)
	u, err := apiURL(peopleBase, "/"+op.RemoteID+":updateContact", url.Values{"updatePersonFields": {strings.Join(fields, ",")}, "personFields": {personFields}})
	if err != nil {
		return "", "", err
	}
	rep, err := p.call(ctx, c, http.MethodPatch, u, nil, person)
	if err != nil {
		return "", "", err
	}
	updated, err := decode(rep.Body)
	if err != nil {
		return "", "", err
	}
	return op.RemoteID, str(updated["etag"]), nil
}
