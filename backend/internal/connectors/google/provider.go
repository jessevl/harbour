// @file provider.go
// @description The Google provider: the account's calendars through Calendar API v3 and its contacts through People API v1, two-way, signed in with the authorization code and PKCE (oauth.go, flow.go). No Gmail in v1: mail is not part of Google yet.
// Used by: internal/server (wireConnectors), internal/seed.
//
// Google is reached only through the connection's client, which is netguard's, or in fake mode the in-process fake. The calendar
// side keeps events as one VCALENDAR per series (mapevent.go); the contacts side maps people to vCard 4.0 (mapcontact.go).
package google

import (
	"context"
	"fmt"
	"net/url"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/connectors"
)

// Options configure the provider; the zero value is production.
type Options struct {
	// AuthorizeURL replaces Google's consent page; with HARBOUR_FAKE=1 it is Harbour's own stand-in route, which the browser can reach.
	AuthorizeURL string
	// RequestOrigin lets the return address default to the address the request came to when no public address is set (HARBOUR_FAKE=1 only).
	RequestOrigin bool
}

// Provider is the "google" provider.
type Provider struct {
	app  core.App
	reg  *connectors.Registry
	opts Options

	mu sync.Mutex // one token refresh at a time
}

// New returns the provider. Register it with the registry and bind its routes.
func New(app core.App, reg *connectors.Registry, opts Options) *Provider {
	if opts.AuthorizeURL == "" {
		opts.AuthorizeURL = authBase
	}
	return &Provider{app: app, reg: reg, opts: opts}
}

// Name is the provider key.
func (*Provider) Name() string { return "google" }

// contactsID is the remote id of the one address book a Google account has.
const contactsID = "contacts"

// maxListPages caps the pages of the calendar list (250 calendars each).
const maxListPages = 40

// calendarList reads every page of the account's calendar list, hidden calendars included: a calendar the person hid
// in Google is still theirs, and leaving it out would read as if it had been deleted (connectors.md, Syncing both ways).
func (p *Provider) calendarList(ctx context.Context, c *connectors.Conn) ([]connectors.Remote, error) {
	var out []connectors.Remote
	token := ""
	for page := 0; ; page++ {
		if page == maxListPages {
			return nil, fmt.Errorf("%w: the calendar list has too many pages", connectors.ErrTooMany)
		}
		q := url.Values{"showHidden": {"true"}, "maxResults": {"250"}}
		if token != "" {
			q.Set("pageToken", token)
		}
		u, err := apiURL(calBase, "/users/me/calendarList", q)
		if err != nil {
			return nil, err
		}
		var list struct {
			Items []struct {
				ID, Summary     string
				SummaryOverride string `json:"summaryOverride"`
				Primary         bool   `json:"primary"`
				BackgroundColor string `json:"backgroundColor"`
				AccessRole      string `json:"accessRole"`
			} `json:"items"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := p.getJSON(ctx, c, u, &list); err != nil {
			return nil, err
		}
		for _, cal := range list.Items {
			if cal.AccessRole == "freeBusyReader" {
				continue // Google lets a person see that someone is busy; there is nothing to copy
			}
			name := cal.SummaryOverride
			if name == "" {
				name = cal.Summary
			}
			out = append(out, connectors.Remote{ID: cal.ID, Kind: "calendar", Name: name, Hue: connectors.NearestHue(cal.BackgroundColor), Primary: cal.Primary})
		}
		if list.NextPageToken == "" {
			return out, nil
		}
		token = list.NextPageToken
	}
}

// Collections lists the calendars (hidden ones too, every page) and the contacts.
func (p *Provider) Collections(ctx context.Context, c *connectors.Conn) ([]connectors.Remote, error) {
	var out []connectors.Remote
	if connectors.Consented(c, "calendar") {
		cals, err := p.calendarList(ctx, c)
		if err != nil {
			return nil, err
		}
		out = append(out, cals...)
	}
	if connectors.Consented(c, "contacts") {
		out = append(out, connectors.Remote{ID: contactsID, Kind: "addressbook", Name: "Contacts", Hue: "gray", Primary: true})
	}
	return out, nil
}

// Pull returns what changed in a calendar or the contacts since the cursor.
func (p *Provider) Pull(ctx context.Context, c *connectors.Conn, r connectors.Remote, cursor string) (connectors.PullResult, error) {
	if r.Kind == "addressbook" {
		return p.pullContacts(ctx, c, cursor)
	}
	return p.pullEvents(ctx, c, r.ID, cursor)
}

// Push sends one local change.
func (p *Provider) Push(ctx context.Context, c *connectors.Conn, r connectors.Remote, op connectors.PushOp) (string, string, error) {
	if r.Kind == "addressbook" {
		return p.pushContact(ctx, c, op)
	}
	return p.pushEvent(ctx, c, r.ID, op)
}
