// @file routes_logo.go
// @description GET /api/mail/logo/{domain} (docs/api/mail.md "Sender logos"): the logo of an organisation that
// writes to the caller, or 404. Only a registrable domain that is not a personal mail provider nor the household's own,
// and that sends mail to one of the caller's accounts, is looked up; the lookup itself (logos.Service) asks only the
// organisation's own DNS and site, from the server. The picture is served as an image only: its sniffed type, nosniff,
// and a CSP that lets an SVG run nothing; the browser may keep it privately for a day.
// Used by: routes_accounts.go (RegisterRoutes calls registerLogoRoutes).
package mail

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/logos"
)

// logoCSP keeps an SVG logo inert even when it is opened on its own.
const logoCSP = "default-src 'none'; style-src 'unsafe-inline'; sandbox"

func registerLogoRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.GET("/api/mail/logo/{domain}", s.logoHandler)
}

func (s *Service) logoHandler(e *core.RequestEvent) error {
	p, err := adultOnly(e)
	if err != nil {
		return err
	}
	none := router.NewNotFoundError("No logo.", nil)
	d := e.Request.PathValue("domain")
	if s.deps.Logos == nil || !logos.ValidDomain(d) {
		return none
	}
	ok, err := s.sendsToMe(p, d)
	if err != nil {
		return e.InternalServerError("", err)
	}
	if !ok {
		return none
	}
	l, found := s.deps.Logos.Get(e.Request.Context(), d)
	if !found {
		return none
	}
	h := e.Response.Header()
	h.Set("Content-Type", l.Type)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", logoCSP)
	h.Set("Cache-Control", "private, max-age=86400")
	e.Response.WriteHeader(http.StatusOK)
	_, err = e.Response.Write(l.Data)
	return err
}

// sendsToMe reports whether an organisation domain (and not the household's own) has sent mail to one of the
// caller's accounts, so a person cannot make the server fetch whatever domain they like.
func (s *Service) sendsToMe(p *household.Person, domain string) (bool, error) {
	v, err := s.newViewer(p)
	if err != nil {
		return false, err
	}
	if v.home[domain] || len(v.accsOf) == 0 {
		return false, nil
	}
	ids := make([]any, 0, len(v.accsOf))
	for id := range v.accsOf {
		ids = append(ids, id)
	}
	var row struct {
		ID string `db:"id"`
	}
	// A domain is letters, digits, dots and hyphens (ValidDomain), so it holds no LIKE wildcard.
	err = s.app.DB().Select("id").From("mail_messages").
		Where(dbx.In("account", ids...)).
		AndWhere(dbx.NewExp("(fromAddr LIKE {:exact} OR fromAddr LIKE {:sub})", dbx.Params{"exact": "%@" + domain, "sub": "%." + domain})).
		Limit(1).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("logo sender of %s: %w", domain, err)
	}
	return true, nil
}
