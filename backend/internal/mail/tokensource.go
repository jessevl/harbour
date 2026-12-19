// @file tokensource.go
// @description TokenSource: where an XOAUTH2 mail account gets its access token. internal/connectors implements it (a Microsoft connector redeems its refresh token for an Outlook token); mail never imports connectors.
// Used by: internal/server (SetTokenSource at wiring), xoauth2.go.
package mail

import "context"

// TokenSource hands out access tokens of a connector. resource is "outlook" for the mail protocols. An error that wraps
// mailsrc.ErrAuth means the provider refused the sign-in (the connector is revoked): the account becomes `reconnect`.
type TokenSource interface {
	AccessToken(ctx context.Context, connectorID, resource string) (string, error)
}

const tokenSourceKey = "harbour.mail.tokensource"

// SetTokenSource plugs in the connectors. It is kept on the app so a Service built before the connectors exist (the
// seed's) finds it later.
func (s *Service) SetTokenSource(ts TokenSource) { s.app.Store().Set(tokenSourceKey, ts) }

func (s *Service) tokenSource() TokenSource {
	ts, _ := s.app.Store().Get(tokenSourceKey).(TokenSource)
	return ts
}
