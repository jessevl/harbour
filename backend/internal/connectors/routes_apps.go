// @file routes_apps.go
// @description Admin settings of the sign-in providers: GET and PUT /api/connectors/apps hold the client ID of the household's Microsoft and Google apps and the Google client secret (sealed). Secrets are never returned.
// Used by: routes.go.
package connectors

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
)

var (
	guidRe   = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	googleRe = regexp.MustCompile(`^[A-Za-z0-9._-]+\.apps\.googleusercontent\.com$`)
)

type appView struct {
	ClientID string `json:"clientId"`
	Set      bool   `json:"set"`
}

func appsContext(provider string) string { return "apps/" + provider }

// ClientID returns the admin's client ID of a provider ("" when none is set).
func (r *Registry) ClientID(provider string) string {
	var id string
	_ = r.app.DB().NewQuery("SELECT clientId FROM connector_apps WHERE provider = {:p}").Bind(dbx.Params{"p": provider}).Row(&id)
	return id
}

// ClientSecret opens the sealed client secret of a provider.
func (r *Registry) ClientSecret(provider string) (string, error) {
	var sealed string
	err := r.app.DB().NewQuery("SELECT clientSecret FROM connector_apps WHERE provider = {:p}").Bind(dbx.Params{"p": provider}).Row(&sealed)
	if errors.Is(err, sql.ErrNoRows) || sealed == "" {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	box, err := r.box()
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return "", err
	}
	plain, err := box.Open(raw, appsContext(provider))
	return string(plain), err
}

// SetApp stores (or, with an empty clientID, removes) a provider's app. secret is sealed; nil keeps the stored one.
func (r *Registry) SetApp(provider, clientID string, secret *string, by string) error {
	if clientID == "" {
		_, err := r.app.DB().NewQuery("DELETE FROM connector_apps WHERE provider = {:p}").Bind(dbx.Params{"p": provider}).Execute()
		return err
	}
	col, err := r.app.FindCollectionByNameOrId("connector_apps")
	if err != nil {
		return err
	}
	rec, err := r.app.FindFirstRecordByData("connector_apps", "provider", provider)
	if err != nil {
		rec = core.NewRecord(col)
		rec.Set("provider", provider)
	}
	rec.Set("clientId", clientID)
	rec.Set("updatedBy", by)
	if secret != nil {
		box, err := r.box()
		if err != nil {
			return err
		}
		if *secret == "" {
			rec.Set("clientSecret", "")
		} else {
			sealed, err := box.Seal([]byte(*secret), appsContext(provider))
			if err != nil {
				return err
			}
			rec.Set("clientSecret", base64.StdEncoding.EncodeToString(sealed))
		}
	}
	return r.app.Save(rec)
}

func (h *handlers) appsAnswer(e *core.RequestEvent) error {
	ret := ""
	if base := strings.TrimRight(h.publicURL(), "/"); base != "" {
		ret = base + "/api/connect/google/return"
	}
	out := map[string]any{"returnUrl": ret}
	for _, p := range []string{"microsoft", "google"} {
		id := h.reg.ClientID(p)
		out[p] = appView{ClientID: id, Set: id != ""}
	}
	return e.JSON(http.StatusOK, out)
}

func (h *handlers) getApps(e *core.RequestEvent) error {
	if _, err := household.Require(e, household.RoleAdult); err != nil {
		return err
	}
	return h.appsAnswer(e)
}

func (h *handlers) putApps(e *core.RequestEvent) error {
	me, err := household.RequireAdmin(e)
	if err != nil {
		return err
	}
	var body map[string]json.RawMessage
	if err := e.BindBody(&body); err != nil {
		return router.NewBadRequestError("Send {microsoft?, google?}.", nil)
	}
	fields := map[string]string{}
	type change struct {
		provider, id string
		secret       *string
	}
	var changes []change
	for _, p := range []string{"microsoft", "google"} {
		raw, ok := body[p]
		if !ok {
			continue
		}
		if string(raw) == "null" {
			changes = append(changes, change{provider: p})
			continue
		}
		var in struct {
			ClientID     string  `json:"clientId"`
			ClientSecret *string `json:"clientSecret"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			fields[p] = "send {clientId}"
			continue
		}
		in.ClientID = strings.TrimSpace(in.ClientID)
		switch {
		case p == "microsoft" && !guidRe.MatchString(in.ClientID):
			fields["microsoft.clientId"] = "a GUID like 0a1b2c3d-4e5f-6789-abcd-ef0123456789"
		case p == "google" && !googleRe.MatchString(in.ClientID):
			fields["google.clientId"] = "ends with .apps.googleusercontent.com"
		case p == "google" && h.publicURL() == "":
			return router.NewApiError(http.StatusConflict, "Google needs the server address: set HARBOUR_PUBLIC_URL on the server first.", nil)
		default:
			changes = append(changes, change{provider: p, id: in.ClientID, secret: in.ClientSecret})
		}
	}
	if len(fields) > 0 {
		return router.NewBadRequestError("Some fields are wrong.", map[string]any{"fields": fields})
	}
	for _, c := range changes {
		if err := h.reg.SetApp(c.provider, c.id, c.secret, me.ID); err != nil {
			return e.InternalServerError("", err)
		}
	}
	return h.appsAnswer(e)
}
