// @file oauth.go
// @description Google's OAuth endpoints, hand-rolled over the connection's client: the authorization address with PKCE S256, the code exchange with the verifier, the refresh token redeemed for an access token, revoke, and Provider.AccessToken (what connectors.TokenProvider asks for).
// Used by: flow.go (consent and return), api.go (the bearer token), provider.go (Revoke).
//
// The household's admin registers a web client in their own Google Cloud project (docs/guides/CONNECT.md) and Google returns the
// browser to `<public address>/api/connect/google/return`. Harbour asks for `access_type=offline` and `prompt=consent` so
// Google always sends a refresh token. Tokens, codes and verifiers are never logged; an error carries Google's error code, not its text.
package google

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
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
	authBase   = "https://accounts.google.com/o/oauth2/v2/auth"
	tokenURL   = "https://oauth2.googleapis.com/token"
	revokeURL  = "https://oauth2.googleapis.com/revoke"
	calBase    = "https://www.googleapis.com/calendar/v3"
	peopleBase = "https://people.googleapis.com/v1"

	resGoogle = "google"

	scopeCalendar = "https://www.googleapis.com/auth/calendar"
	scopeContacts = "https://www.googleapis.com/auth/contacts"
)

// newVerifier makes a PKCE code verifier (RFC 7636): 32 random bytes, base64url, 43 characters.
func newVerifier() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("random verifier: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func challengeOf(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// authorizeURL is the address the browser is sent to. The scopes are the least that work: the calendar scope always (the
// account's address is the primary calendar's id), the contacts scope when contacts are connected.
func authorizeURL(base, clientID, redirect, state, verifier string, contacts bool) string {
	scope := scopeCalendar
	if contacts {
		scope += " " + scopeContacts
	}
	q := url.Values{"client_id": {clientID}, "redirect_uri": {redirect}, "response_type": {"code"}, "scope": {scope}, "state": {state},
		"access_type": {"offline"}, "prompt": {"consent"}, "code_challenge": {challengeOf(verifier)}, "code_challenge_method": {"S256"}}
	return base + "?" + q.Encode()
}

type tokenAnswer struct {
	Status       int
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Error        string `json:"error"`
}

// postForm posts to the token or revoke endpoint. A network failure or a 5xx is ErrUnreachable; a 429 carries Retry-After.
func postForm(ctx context.Context, hc *http.Client, endpoint string, form url.Values) (tokenAnswer, error) {
	var a tokenAnswer
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return a, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return a, fmt.Errorf("%w: Google did not answer", connectors.ErrUnreachable)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return a, &connectors.RateLimitedError{After: retryAfter(resp.Header)}
	case resp.StatusCode >= 500:
		return a, fmt.Errorf("%w: Google status %d", connectors.ErrUnreachable, resp.StatusCode)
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

// exchange redeems an authorization code with the PKCE verifier.
func (p *Provider) exchange(ctx context.Context, code, verifier, redirect string) (tokenAnswer, error) {
	secret, err := p.reg.ClientSecret("google")
	if err != nil {
		return tokenAnswer{}, fmt.Errorf("read the Google client secret: %w", err)
	}
	return postForm(ctx, p.reg.HTTPClient(), tokenURL, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier},
		"redirect_uri": {redirect}, "client_id": {p.reg.ClientID("google")}, "client_secret": {secret}})
}

// revokedErrors are the answers that mean the grant is over: the person must sign in again.
var revokedErrors = map[string]bool{"invalid_grant": true, "invalid_client": true, "unauthorized_client": true, "access_denied": true}

// AccessToken implements connectors.TokenProvider: a valid access token, refreshed when it expires within two minutes. A refused
// refresh token is connectors.ErrRevoked.
func (p *Provider) AccessToken(ctx context.Context, c *connectors.Conn, resource string) (string, error) {
	if resource != resGoogle {
		return "", fmt.Errorf("google has no %q resource", resource)
	}
	if a, ok := c.Tokens.Access[resGoogle]; ok && a.Token != "" && c.Now().Add(2*time.Minute).Before(a.Expires) {
		return a.Token, nil
	}
	return p.refresh(ctx, c)
}

func (p *Provider) refresh(ctx context.Context, c *connectors.Conn) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	clientID := p.reg.ClientID("google")
	if clientID == "" {
		return "", fmt.Errorf("%w: no Google client ID is set", connectors.ErrRevoked)
	}
	if c.Tokens.Refresh == "" {
		return "", fmt.Errorf("%w: no refresh token", connectors.ErrRevoked)
	}
	secret, err := p.reg.ClientSecret("google")
	if err != nil {
		return "", fmt.Errorf("read the Google client secret: %w", err)
	}
	a, err := postForm(ctx, c.HTTP, tokenURL, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.Tokens.Refresh}, "client_id": {clientID}, "client_secret": {secret}})
	if err != nil {
		return "", err
	}
	switch {
	case a.Status == http.StatusOK && a.AccessToken != "":
	case revokedErrors[a.Error] || a.Status == http.StatusUnauthorized:
		return "", fmt.Errorf("%w: Google refused the refresh token (%s)", connectors.ErrRevoked, a.Error)
	default:
		return "", fmt.Errorf("google refused the token request (%d %s)", a.Status, a.Error)
	}
	if c.Tokens.Access == nil {
		c.Tokens.Access = map[string]connectors.Access{}
	}
	c.Tokens.Access[resGoogle] = connectors.Access{Token: a.AccessToken, Expires: c.Now().Add(time.Duration(a.ExpiresIn) * time.Second)}
	if a.RefreshToken != "" {
		c.Tokens.Refresh = a.RefreshToken
	}
	c.Tokens.MarkDirty()
	return a.AccessToken, nil
}

// Revoke ends the grant at Google. A grant that is gone already needs nothing; a failure to reach Google leaves it to the
// person (the framework forgets the tokens either way).
func (p *Provider) Revoke(ctx context.Context, c *connectors.Conn) (connectors.RevokeResult, error) {
	tok := c.Tokens.Refresh
	if tok == "" {
		tok = c.Tokens.Access[resGoogle].Token
	}
	if tok == "" {
		return connectors.NotNeeded, nil
	}
	a, err := postForm(ctx, c.HTTP, revokeURL, url.Values{"token": {tok}})
	switch {
	case err != nil:
		return connectors.ForgetOnly, err
	case a.Status == http.StatusOK:
		return connectors.RevokedAtProvider, nil
	case a.Error == "invalid_token":
		return connectors.NotNeeded, nil
	}
	return connectors.ForgetOnly, errors.New("google did not revoke the grant")
}
