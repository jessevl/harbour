// @file connect.go
// @description POST /api/connect/icloud and POST /api/connect/caldav: sign in to an Apple Account with an app-specific password, or to another CalDAV and CardDAV server with a user name and password. The credentials are tried against the server first (a PROPFIND of the principal), then the connector, its mail account and the first check are made in one step.
// Used by: internal/server (RegisterRoutes).
//
// There is no flow to follow: nothing waits for a person, so the answer is the connector itself. A password the server refuses is 422 and
// nothing is stored. Signing in again to the same account is Reconnect (connectors.Create replaces the tokens).
package icloud

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/connectors"
	"harbour/internal/connectors/icloud/davclient"
	"harbour/internal/discover"
	"harbour/internal/household"
)

// Discoverer is what the CalDAV provider needs of discover: where an address's servers are, and its mail settings.
type Discoverer interface {
	DAV(ctx context.Context, address string) discover.DAV
	Discover(ctx context.Context, address string) (discover.Settings, error)
}

// Options configure the routes; the zero value is production.
type Options struct {
	Discover Discoverer
	// IMAP and SMTP replace the iCloud mail servers of the account a sign-in creates (tests point them at the mail fakes).
	IMAP, SMTP *connectors.MailEndpoint
	LAN        bool
}

// Routes binds the two endpoints.
type Routes struct {
	app  core.App
	reg  *connectors.Registry
	opts Options
}

// NewRoutes returns the handlers over a registry.
func NewRoutes(app core.App, reg *connectors.Registry, opts Options) *Routes {
	return &Routes{app: app, reg: reg, opts: opts}
}

// RegisterRoutes binds POST /api/connect/icloud and POST /api/connect/caldav.
func RegisterRoutes(r *router.Router[*core.RequestEvent], h *Routes) {
	r.POST("/api/connect/icloud", func(e *core.RequestEvent) error { return h.connect(e, "icloud") })
	r.POST("/api/connect/caldav", func(e *core.RequestEvent) error { return h.connect(e, "caldav") })
}

var appPassword = regexp.MustCompile(`^[a-zA-Z]{4}-[a-zA-Z]{4}-[a-zA-Z]{4}-[a-zA-Z]{4}$`)

type request struct {
	Email       string `json:"email"`
	AppPassword string `json:"appPassword"`
	Password    string `json:"password"`
	Server      string `json:"server"`
	// LAN allows the CalDAV and CardDAV servers (and the mail account's) on the local network; admins only.
	LAN bool `json:"lan"`
	connectors.Purpose
}

func fieldError(field, msg string) error {
	return router.NewBadRequestError("Some fields are wrong.", map[string]any{"fields": map[string]string{field: msg}})
}

func (h *Routes) connect(e *core.RequestEvent, provider string) error {
	me, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	var in request
	if err := e.BindBody(&in); err != nil {
		return router.NewBadRequestError("Send {email, password, calendar, contacts, mail}.", nil)
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if a, err := mail.ParseAddress(in.Email); err != nil || a.Address != in.Email {
		return fieldError("email", "Enter an e-mail address.")
	}
	password := in.Password
	if provider == "icloud" {
		password = strings.TrimSpace(in.AppPassword)
		if !appPassword.MatchString(password) {
			return fieldError("appPassword", "An app-specific password looks like xxxx-xxxx-xxxx-xxxx.")
		}
	}
	if password == "" {
		return fieldError("password", "Enter the password.")
	}
	if err := in.Purpose.Validate(); err != nil {
		var ve *connectors.ValidationError
		if errors.As(err, &ve) {
			return fieldError(ve.Field, ve.Message)
		}
		return err
	}
	if in.LAN && !me.Admin {
		return router.NewForbiddenError("Only an admin can allow a server on the local network.", nil)
	}
	ctx := e.Request.Context()
	caldav, carddav, label := CalDAVBase, CardDAVBase, "iCloud"
	if provider == "caldav" {
		if caldav, carddav, label, err = h.servers(ctx, in); err != nil {
			return err
		}
	}
	perms, parts := in.Purpose.Grants()
	tokens := &connectors.Tokens{Password: password, Extra: map[string]string{"caldav": caldav, "carddav": carddav, "parts": parts}}
	if in.LAN && provider == "caldav" {
		tokens.Extra["lan"] = "1"
	}
	conn := &connectors.Conn{User: me.ID, Provider: provider, Account: in.Email, HTTP: h.reg.HTTPClientFor(tokens), Now: h.reg.Now, Tokens: tokens}
	if err := h.check(ctx, provider, conn, in.Purpose); err != nil {
		return err
	}
	rec, existed, err := h.reg.Create(ctx, connectors.CreateSpec{User: me.ID, Provider: provider, Account: in.Email, Label: label, Tokens: *conn.Tokens, Permissions: perms})
	if err != nil {
		return connectorError(e, err)
	}
	code := ""
	if existed && h.reg.HasMail(rec.Id) {
		// A reconnect with a new password: the mail account signs in with it too.
		if err := h.reg.SetMailPassword(ctx, me, rec.Id, password); err != nil {
			code = "mail"
		}
	} else if in.Mail && !h.reg.HasMail(rec.Id) {
		if err := h.mailAccount(ctx, me, rec, provider, in.Email, password, in.LAN); err != nil {
			code = "mail"
		}
	}
	if c := h.reg.FinishSetup(ctx, rec, in.Purpose); c != "" && code == "" {
		code = c
	}
	view, err := h.reg.Full(ctx, rec)
	if err != nil {
		return e.InternalServerError("", err)
	}
	raw, _ := json.Marshal(view)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	out["error"] = code
	return e.JSON(http.StatusCreated, out)
}

func connectorError(e *core.RequestEvent, err error) error {
	var ve *connectors.ValidationError
	if errors.As(err, &ve) {
		return fieldError(ve.Field, ve.Message)
	}
	return e.InternalServerError("", err)
}

// servers finds the CalDAV and CardDAV addresses of a CalDAV sign-in: the one the person gave, or what discover finds.
func (h *Routes) servers(ctx context.Context, in request) (caldav, carddav, label string, err error) {
	if s := strings.TrimSpace(in.Server); s != "" {
		u, perr := url.Parse(s)
		if perr != nil || u.Scheme != "https" || u.Hostname() == "" {
			return "", "", "", fieldError("server", "Enter the server's address, starting with https://.")
		}
		return s, s, u.Hostname(), nil
	}
	if h.opts.Discover == nil {
		return "", "", "", router.NewApiError(http.StatusUnprocessableEntity, "Harbour could not find a calendar server for this address. Enter the server's address.", nil)
	}
	d := h.opts.Discover.DAV(ctx, in.Email)
	if !d.Found() {
		return "", "", "", router.NewApiError(http.StatusUnprocessableEntity, "Harbour could not find a calendar server for this address. Enter the server's address.", nil)
	}
	name := d.CalDAV
	if name == "" {
		name = d.CardDAV
	}
	label = in.Email[strings.IndexByte(in.Email, '@')+1:]
	if u, perr := url.Parse(name); perr == nil && u.Hostname() != "" {
		label = u.Hostname()
	}
	return d.CalDAV, d.CardDAV, label, nil
}

// check tries the credentials against each service the purpose needs (the calendar server for a mail-only sign-in).
func (h *Routes) check(ctx context.Context, provider string, conn *connectors.Conn, p connectors.Purpose) error {
	prov := New(provider)
	cl := prov.client(conn)
	wantCal, wantCards := p.Calendar || p.Contacts == "none", p.Contacts != "none"
	for _, svc := range []struct {
		book bool
		want bool
		part string
	}{{false, wantCal, "calendar"}, {true, wantCards, "contacts"}} {
		if !svc.want {
			continue
		}
		base := prov.base(conn, svc.book)
		if base == "" {
			return router.NewApiError(http.StatusUnprocessableEntity, "This server has no "+svc.part+" service.", nil)
		}
		principal, err := cl.Principal(ctx, base)
		if err == nil {
			_, err = cl.Home(ctx, principal, svc.book)
		}
		switch {
		case err == nil:
		case errors.Is(err, davclient.ErrUnauthorized):
			if provider == "icloud" {
				return router.NewApiError(http.StatusUnprocessableEntity, "Apple did not accept this app-specific password.", nil)
			}
			return router.NewApiError(http.StatusUnprocessableEntity, "The server did not accept this user name and password.", nil)
		case errors.Is(err, davclient.ErrUnreachable):
			return router.NewApiError(http.StatusServiceUnavailable, "The server did not answer. Try again in a moment.", nil)
		default:
			return router.NewApiError(http.StatusUnprocessableEntity, "This server has no "+svc.part+" service.", nil)
		}
	}
	return nil
}

// mailAccount creates the mail account of a sign-in with the same password: iCloud Mail's servers, or what discover found.
func (h *Routes) mailAccount(ctx context.Context, me *household.Person, rec *core.Record, provider, address, password string, lan bool) error {
	spec := connectors.MailAccountSpec{Owner: me.ID, Address: address, Name: rec.GetString("label"), Connector: rec.Id, Password: password, LAN: h.opts.LAN || lan,
		IMAP: connectors.MailEndpoint{Host: "imap.mail.me.com", Port: 993, Security: "tls"}, SMTP: connectors.MailEndpoint{Host: "smtp.mail.me.com", Port: 587, Security: "starttls"}}
	if provider == "caldav" {
		if h.opts.Discover == nil {
			return connectors.ErrNoMail
		}
		s, err := h.opts.Discover.Discover(ctx, address)
		if err != nil || s.IMAP.Host == "" || s.SMTP.Host == "" {
			return errors.New("no mail settings found")
		}
		spec.IMAP = connectors.MailEndpoint{Host: s.IMAP.Host, Port: s.IMAP.Port, Security: string(s.IMAP.Security)}
		spec.SMTP = connectors.MailEndpoint{Host: s.SMTP.Host, Port: s.SMTP.Port, Security: string(s.SMTP.Security)}
	}
	if h.opts.IMAP != nil {
		spec.IMAP = *h.opts.IMAP
	}
	if h.opts.SMTP != nil {
		spec.SMTP = *h.opts.SMTP
	}
	_, err := h.reg.CreateMailAccountWithPassword(ctx, me, spec)
	return err
}
