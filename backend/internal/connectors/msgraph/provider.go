// @file provider.go
// @description The Microsoft provider: Outlook.com, Hotmail and Microsoft 365 through the Graph API. It lists calendars and the default address book, pulls and pushes through Graph's delta queries and signs in with a device code (oauth.go, flow.go).
// Used by: internal/server (wireConnectors), internal/seed.
//
// One consent covers Graph and Outlook (IMAP, SMTP): the refresh token is redeemed per resource, so the same connector gives
// the sync a Graph token and mail an Outlook token for XOAUTH2 (connectors.TokenProvider). Graph and the login host are
// reached only through the connection's client, which is netguard's, or in fake mode the in-process fake.
package msgraph

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/connectors"
)

// Options configure the provider; the zero value is production.
type Options struct {
	// PollEvery turns the seconds Microsoft asks for between polls of the token endpoint into a wait. Nil is seconds.
	PollEvery func(seconds int) time.Duration
	// IMAP and SMTP replace the Outlook mail servers of the account a sign-in creates (tests point them at the mail fakes).
	IMAP, SMTP *connectors.MailEndpoint
	// LAN lets the mail account reach those hosts on the local network (tests).
	LAN bool
}

// Provider is the "microsoft" provider.
type Provider struct {
	app  core.App
	reg  *connectors.Registry
	opts Options

	mu sync.Mutex // one token refresh at a time
}

// New returns the provider. Register it with the registry and bind its routes and job (RegisterRoutes, RegisterJobs).
func New(app core.App, reg *connectors.Registry, opts Options) *Provider {
	return &Provider{app: app, reg: reg, opts: opts}
}

// Name is the provider key.
func (*Provider) Name() string { return "microsoft" }

// hues maps Graph's calendar colours to Harbour's ten hues.
var hues = map[string]string{"lightBlue": "blue", "lightGreen": "green", "lightOrange": "orange", "lightGray": "gray", "lightYellow": "yellow",
	"lightTeal": "teal", "lightPink": "pink", "lightBrown": "brown", "lightRed": "red", "maxColor": "purple"}

// maxListPages caps the pages of the calendar list.
const maxListPages = 40

// calendars reads every page of /me/calendars, following @odata.nextLink: a calendar on a later page left out would read
// as if it had been deleted (connectors.md, Syncing both ways).
func (p *Provider) calendars(ctx context.Context, c *connectors.Conn) ([]obj, error) {
	var out []obj
	ref := "/me/calendars"
	for page := 0; ref != ""; page++ {
		if page == maxListPages {
			return nil, fmt.Errorf("%w: the calendar list has too many pages", connectors.ErrTooMany)
		}
		var cals struct {
			Value    []obj  `json:"value"`
			NextLink string `json:"@odata.nextLink"`
		}
		if err := p.getJSON(ctx, c, ref, nil, &cals); err != nil {
			return nil, err
		}
		out = append(out, cals.Value...)
		ref = cals.NextLink
	}
	return out, nil
}

// Collections lists the calendars (every page) and the default address book.
func (p *Provider) Collections(ctx context.Context, c *connectors.Conn) ([]connectors.Remote, error) {
	var out []connectors.Remote
	if consented(c, "calendar") {
		cals, err := p.calendars(ctx, c)
		if err != nil {
			return nil, err
		}
		for _, cal := range cals {
			hue := hues[str(cal["color"])]
			if hue == "" {
				hue = "blue"
			}
			out = append(out, connectors.Remote{ID: str(cal["id"]), Kind: "calendar", Name: str(cal["name"]), Hue: hue, Primary: isTrue(cal, "isDefaultCalendar")})
		}
	}
	if consented(c, "contacts") {
		out = append(out, connectors.Remote{ID: "contacts", Kind: "addressbook", Name: "Contacts", Hue: "gray", Primary: true})
	}
	return out, nil
}

// Revoke: Microsoft has no way for an app to end its own grant here; the person removes Harbour at account.microsoft.com.
func (*Provider) Revoke(context.Context, *connectors.Conn) (connectors.RevokeResult, error) {
	return connectors.ForgetOnly, nil
}

// consented says whether the sign-in asked for a part ("calendar", "contacts", "mail"); a connector from before the
// record existed counts as having everything.
func consented(c *connectors.Conn, part string) bool {
	list, ok := c.Tokens.Extra["parts"]
	if !ok {
		return true
	}
	for _, p := range strings.Split(list, ",") {
		if p == part {
			return true
		}
	}
	return false
}
