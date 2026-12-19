// @file flow.go
// @description The Google sign-in: POST /api/connect/google starts a flow (connect_flows, 15 minutes, the PKCE verifier sealed) and answers with the consent address; GET /api/connect/google/return receives the browser back with the code (or access_denied), redeems it with the verifier, sets up the connector and sends the browser on to where the person came from.
// Used by: internal/server (RegisterRoutes).
//
// The return endpoint needs no session: the flow's `state` (its id, 15 random characters, used once) proves who started it, and no
// cookie is set. A missing, used or expired state goes to /settings/connectors?error=expired. The page shows what the flow ended
// as (GET /api/connect/flows/{id}, or the `connect/<id>` realtime topic).
package google

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/connectors"
	"harbour/internal/household"
	"harbour/internal/jobs"
	"harbour/internal/realtime"
	"harbour/internal/secrets"
)

// flowLife is how long a consent works.
const flowLife = 15 * time.Minute

const defaultBack = "/settings/connectors"

// RegisterRoutes binds POST /api/connect/google and GET /api/connect/google/return. publicURL gives the server's public address.
func RegisterRoutes(r *router.Router[*core.RequestEvent], p *Provider, publicURL func() string) {
	h := &routes{p: p, publicURL: publicURL}
	r.POST("/api/connect/google", h.start)
	r.GET("/api/connect/google/return", h.ret)
}

type routes struct {
	p         *Provider
	publicURL func() string
}

func flowContext(id string) string { return "flows/" + id }

func (h *routes) redirectURI(e *core.RequestEvent) string {
	base := strings.TrimRight(h.publicURL(), "/")
	if base == "" && h.p.opts.RequestOrigin { // HARBOUR_FAKE=1 without an address: the browser is on this server
		scheme := "http"
		if e.Request.TLS != nil {
			scheme = "https"
		}
		base = scheme + "://" + e.Request.Host
	}
	return base + "/api/connect/google/return"
}

func (p *Provider) now() time.Time {
	if m := jobs.Get(p.app); m != nil {
		return m.Now()
	}
	return time.Now()
}

func (h *routes) start(e *core.RequestEvent) error {
	me, err := household.Require(e, household.RoleAdult)
	if err != nil {
		return err
	}
	p := h.p
	var in connectors.Purpose
	if err := e.BindBody(&in); err != nil {
		return router.NewBadRequestError("Send {calendar, contacts, returnTo}.", nil)
	}
	if in.Mail {
		return router.NewBadRequestError("Some fields are wrong.", map[string]any{"fields": map[string]string{"mail": "Gmail comes later. Google connects calendar and contacts now."}})
	}
	if err := in.Validate(); err != nil {
		var ve *connectors.ValidationError
		if errors.As(err, &ve) {
			return router.NewBadRequestError("Some fields are wrong.", map[string]any{"fields": map[string]string{ve.Field: ve.Message}})
		}
		return err
	}
	clientID := p.reg.ClientID("google")
	if clientID == "" {
		return router.NewApiError(http.StatusConflict, "Ask your admin to add Google under Connectors.", nil)
	}
	if strings.HasPrefix(h.redirectURI(e), "/") {
		return router.NewApiError(http.StatusConflict, "Google needs the server address: set HARBOUR_PUBLIC_URL on the server first.", nil)
	}
	verifier, err := newVerifier()
	if err != nil {
		return e.InternalServerError("", err)
	}
	col, err := p.app.FindCollectionByNameOrId("connect_flows")
	if err != nil {
		return e.InternalServerError("", err)
	}
	rec := core.NewRecord(col)
	rec.Id = core.GenerateDefaultRandomId()
	box, err := secrets.ForApp(p.app)
	if err != nil {
		return e.InternalServerError("", err)
	}
	sealed, err := box.Seal([]byte(verifier), flowContext(rec.Id))
	if err != nil {
		return e.InternalServerError("", err)
	}
	for k, v := range map[string]any{"user": me.ID, "provider": "google", "state": "pending", "secret": base64.StdEncoding.EncodeToString(sealed),
		"purpose": in, "returnTo": in.ReturnTo, "expiresAt": p.now().Add(flowLife).UTC().Format("2006-01-02 15:04:05.000Z")} {
		rec.Set(k, v)
	}
	if err := p.app.Save(rec); err != nil {
		return e.InternalServerError("", err)
	}
	view := flowView(rec)
	view["authorizeUrl"] = authorizeURL(p.opts.AuthorizeURL, clientID, h.redirectURI(e), rec.Id, verifier, in.Contacts != "none")
	return e.JSON(http.StatusCreated, view)
}

// flowView is the flow as GET /api/connect/flows/{id} shows it.
func flowView(rec *core.Record) map[string]any {
	var connector any
	if c := rec.GetString("connector"); c != "" {
		connector = c
	}
	return map[string]any{"id": rec.Id, "provider": rec.GetString("provider"), "state": rec.GetString("state"), "userCode": "", "verificationUri": "",
		"expiresAt": rec.GetDateTime("expiresAt").Time().UTC().Format(time.RFC3339), "connector": connector, "error": rec.GetString("error")}
}

// end closes a flow with a state and a short error code and tells the person who started it.
func (p *Provider) end(rec *core.Record, state, code string) {
	rec.Set("state", state)
	rec.Set("error", code)
	rec.Set("secret", "") // the verifier is of no use any more
	if err := p.app.Save(rec); err != nil {
		return
	}
	owner, view := rec.GetString("user"), flowView(rec)
	realtime.Publish(p.app, "connect/"+rec.Id, func(viewer *core.Record) (any, bool) { return view, viewer.Id == owner })
}

// ret receives the browser back from Google.
func (h *routes) ret(e *core.RequestEvent) error {
	p := h.p
	q := e.Request.URL.Query()
	rec, err := p.app.FindRecordById("connect_flows", q.Get("state"))
	if err != nil || rec.GetString("provider") != "google" || rec.GetString("state") != "pending" || rec.GetString("secret") == "" ||
		!p.now().Before(rec.GetDateTime("expiresAt").Time()) {
		return e.Redirect(http.StatusSeeOther, defaultBack+"?error=expired")
	}
	verifier, err := h.verifier(rec)
	rec.Set("secret", "") // the state is used once, whatever follows
	if serr := p.app.Save(rec); serr != nil || err != nil {
		return e.Redirect(http.StatusSeeOther, defaultBack+"?error=expired")
	}
	back := backOf(rec)
	switch {
	case q.Get("error") == "access_denied":
		p.end(rec, "denied", "")
	case q.Get("error") != "" || q.Get("code") == "":
		p.end(rec, "failed", "refused")
	default:
		h.finish(e, rec, q.Get("code"), verifier)
	}
	return e.Redirect(http.StatusSeeOther, back+sepOf(back)+"flow="+url.QueryEscape(rec.Id))
}

func backOf(rec *core.Record) string {
	back := rec.GetString("returnTo")
	if back == "" || !connectors.LocalPath(back) {
		return defaultBack
	}
	return back
}

func sepOf(u string) string {
	if strings.Contains(u, "?") {
		return "&"
	}
	return "?"
}

func (h *routes) verifier(rec *core.Record) (string, error) {
	box, err := secrets.ForApp(h.p.app)
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(rec.GetString("secret"))
	if err != nil {
		return "", err
	}
	plain, err := box.Open(raw, flowContext(rec.Id))
	return string(plain), err
}

// finish redeems the code and sets up the connector: the account read from the primary calendar's id, the connector with its sealed
// tokens (or the existing one, reconnected), the first check and, with "Move them into Harbour", the move.
func (h *routes) finish(e *core.RequestEvent, rec *core.Record, code, verifier string) {
	ctx := e.Request.Context()
	p := h.p
	ans, err := p.exchange(ctx, code, verifier, h.redirectURI(e))
	switch {
	case err != nil:
		p.end(rec, "failed", "error")
		return
	case ans.Status != http.StatusOK || ans.AccessToken == "":
		p.end(rec, "failed", "refused")
		return
	case ans.RefreshToken == "":
		p.end(rec, "failed", "refused") // prompt=consent always gives one; without it the connection could not last
		return
	}
	pu := purposeOf(rec)
	_, parts := pu.Grants()
	tokens := connectors.Tokens{Refresh: ans.RefreshToken, Extra: map[string]string{"parts": parts},
		Access: map[string]connectors.Access{resGoogle: {Token: ans.AccessToken, Expires: p.reg.Now().Add(time.Duration(ans.ExpiresIn) * time.Second)}}}
	conn := &connectors.Conn{User: rec.GetString("user"), Provider: "google", Tokens: &tokens, HTTP: p.reg.HTTPClient(), Now: p.reg.Now}
	address, err := p.primaryAddress(ctx, conn)
	if err != nil || address == "" {
		p.end(rec, "failed", "profile")
		return
	}
	perms, _ := pu.Grants()
	c, _, err := p.reg.Create(ctx, connectors.CreateSpec{User: rec.GetString("user"), Provider: "google", Account: address, Label: "Google", Tokens: tokens, Permissions: perms})
	if err != nil {
		p.end(rec, "failed", "error")
		return
	}
	code2 := p.reg.FinishSetup(ctx, c, pu)
	rec.Set("connector", c.Id)
	p.end(rec, "done", code2)
}

// primaryAddress reads the account's address from the primary calendar's id.
func (p *Provider) primaryAddress(ctx context.Context, c *connectors.Conn) (string, error) {
	u, err := apiURL(calBase, "/users/me/calendarList", nil)
	if err != nil {
		return "", err
	}
	var list struct {
		Items []struct {
			ID      string `json:"id"`
			Primary bool   `json:"primary"`
		} `json:"items"`
	}
	if err := p.getJSON(ctx, c, u, &list); err != nil {
		return "", err
	}
	for _, it := range list.Items {
		if it.Primary {
			return strings.ToLower(strings.TrimSpace(it.ID)), nil
		}
	}
	return "", nil
}

func purposeOf(rec *core.Record) connectors.Purpose {
	var pu connectors.Purpose
	_ = json.Unmarshal([]byte(rec.GetString("purpose")), &pu)
	return pu
}
