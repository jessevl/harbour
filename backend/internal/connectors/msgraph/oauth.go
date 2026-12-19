// @file oauth.go
// @description Microsoft's OAuth endpoints: the device code request and its polling, the refresh token redeemed per resource (Graph or Outlook), and Provider.AccessToken, which is what connectors.TokenProvider asks for and what mail's XOAUTH2 uses.
// Used by: flow.go (device code), graph.go (Graph token), the framework (AccessToken).
//
// The login host is `login.microsoftonline.com/common`: the household's admin registers a public client that accepts personal
// and work accounts (docs/guides/CONNECT.md). Tokens and codes are never logged; an error carries Microsoft's error code, not its text.
package msgraph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"harbour/internal/connectors"
)

const (
	loginBase = "https://login.microsoftonline.com/common/oauth2/v2.0"
	graphBase = "https://graph.microsoft.com/v1.0"

	resGraph   = "graph"
	resOutlook = "outlook"
)

// Scopes asked for at sign-in, and what each part needs (connectors.md, Providers).
const (
	scopeBase     = "offline_access User.Read"
	scopeCalendar = "Calendars.ReadWrite"
	scopeContacts = "Contacts.ReadWrite"
	scopeMail     = "https://outlook.office.com/IMAP.AccessAsUser.All https://outlook.office.com/SMTP.Send"
)

func scopesFor(calendar, contacts, mail bool) string {
	s := scopeBase
	if calendar {
		s += " " + scopeCalendar
	}
	if contacts {
		s += " " + scopeContacts
	}
	if mail {
		s += " " + scopeMail
	}
	return s
}

// resourceScope is the scope a refresh token is redeemed with for a resource.
func resourceScope(resource string) string {
	if resource == resOutlook {
		return "https://outlook.office.com/.default offline_access"
	}
	return "https://graph.microsoft.com/.default offline_access"
}

// oauthAnswer is a token endpoint reply.
type oauthAnswer struct {
	Status       int
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Error        string `json:"error"`
	DeviceCode   string `json:"device_code"`
	UserCode     string `json:"user_code"`
	VerifyURI    string `json:"verification_uri"`
	Interval     int    `json:"interval"`
}

// postForm posts to a login endpoint. A network failure or a 5xx is ErrUnreachable; a 429 carries Retry-After.
func postForm(ctx context.Context, hc *http.Client, endpoint string, form url.Values) (oauthAnswer, error) {
	var a oauthAnswer
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return a, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return a, fmt.Errorf("%w: the sign-in service did not answer", connectors.ErrUnreachable)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return a, &connectors.RateLimitedError{After: retryAfter(resp.Header)}
	case resp.StatusCode >= 500:
		return a, fmt.Errorf("%w: sign-in service status %d", connectors.ErrUnreachable, resp.StatusCode)
	}
	_ = json.Unmarshal(body, &a)
	a.Status = resp.StatusCode
	return a, nil
}

func retryAfter(h http.Header) time.Duration {
	if n, err := strconv.Atoi(h.Get("Retry-After")); err == nil && n > 0 {
		return time.Duration(min(n, 3600)) * time.Second
	}
	return 30 * time.Second
}

// revokedErrors are the answers that mean the grant is over: the person must sign in again.
var revokedErrors = map[string]bool{"invalid_grant": true, "interaction_required": true, "consent_required": true, "invalid_client": true, "unauthorized_client": true}

// AccessToken implements connectors.TokenProvider: a valid token for "graph" or "outlook", refreshed when it expires
// within two minutes. A refused refresh is connectors.ErrRevoked.
func (p *Provider) AccessToken(ctx context.Context, c *connectors.Conn, resource string) (string, error) {
	if resource != resGraph && resource != resOutlook {
		return "", fmt.Errorf("microsoft has no %q resource", resource)
	}
	if a, ok := c.Tokens.Access[resource]; ok && a.Token != "" && c.Now().Add(2*time.Minute).Before(a.Expires) {
		return a.Token, nil
	}
	return p.refresh(ctx, c, resource)
}

func (p *Provider) refresh(ctx context.Context, c *connectors.Conn, resource string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	clientID := p.reg.ClientID("microsoft")
	if clientID == "" {
		return "", fmt.Errorf("%w: no Microsoft client ID is set", connectors.ErrRevoked)
	}
	if c.Tokens.Refresh == "" {
		return "", fmt.Errorf("%w: no refresh token", connectors.ErrRevoked)
	}
	a, err := postForm(ctx, c.HTTP, loginBase+"/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.Tokens.Refresh},
		"client_id": {clientID}, "scope": {resourceScope(resource)}})
	if err != nil {
		return "", err
	}
	switch {
	case a.Status == http.StatusOK && a.AccessToken != "":
	case revokedErrors[a.Error] || a.Status == http.StatusUnauthorized:
		return "", fmt.Errorf("%w: Microsoft refused the refresh token (%s)", connectors.ErrRevoked, a.Error)
	default:
		return "", fmt.Errorf("microsoft refused the token request (%d %s)", a.Status, a.Error)
	}
	if c.Tokens.Access == nil {
		c.Tokens.Access = map[string]connectors.Access{}
	}
	c.Tokens.Access[resource] = connectors.Access{Token: a.AccessToken, Expires: c.Now().Add(time.Duration(a.ExpiresIn) * time.Second)}
	if a.RefreshToken != "" {
		c.Tokens.Refresh = a.RefreshToken
	}
	c.Tokens.MarkDirty()
	return a.AccessToken, nil
}

// errNotFound marks a Graph answer that is a 404.
var errNotFound = errors.New("msgraph: not found")
