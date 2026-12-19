// @file xoauth2.go
// @description XOAUTH2 for the IMAP fake: AcceptTokens makes the server offer AUTH=XOAUTH2 and sign a client in when the function approves the user and token, as Outlook does for a token its OAuth service issued. Password sign-in keeps working.
// Used by: the connectors tests (a Microsoft account's mail), through imapfake.New.
package imapfake

import (
	"errors"
	"strings"

	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-sasl"
)

// AcceptTokens turns on XOAUTH2: ok says whether token is valid for user. Call it before a client connects.
func (f *Fake) AcceptTokens(ok func(user, token string) bool) {
	f.tokenMu.Lock()
	f.tokens = ok
	f.tokenMu.Unlock()
}

func (f *Fake) tokenOK(user, token string) bool {
	f.tokenMu.Lock()
	ok := f.tokens
	f.tokenMu.Unlock()
	return ok != nil && ok(user, token)
}

// tokenSession is imapmemserver's session with SASL: it embeds the user session so every extension the memory server
// has (MOVE, IDLE, UIDPLUS, ...) stays.
type tokenSession struct {
	*imapmemserver.UserSession // nil until signed in
	f                          *Fake
	user                       *imapmemserver.User
}

var _ imapserver.SessionSASL = (*tokenSession)(nil)

// Logins is how many password sign-ins the server has been asked for, right or wrong.
func (f *Fake) Logins() int { return int(f.logins.Load()) }

func (s *tokenSession) Login(username, password string) error {
	s.f.logins.Add(1)
	if err := s.user.Login(username, password); err != nil {
		return err
	}
	s.UserSession = imapmemserver.NewUserSession(s.user)
	return nil
}

func (s *tokenSession) AuthenticateMechanisms() []string { return []string{"PLAIN", "XOAUTH2"} }

func (s *tokenSession) Authenticate(mech string) (sasl.Server, error) {
	switch mech {
	case "PLAIN":
		return sasl.NewPlainServer(func(_, username, password string) error { return s.Login(username, password) }), nil
	case "XOAUTH2":
		return xoauth2Server{func(user, token string) error {
			if user != s.f.Username || !s.f.tokenOK(user, token) {
				return imapserver.ErrAuthFailed
			}
			s.UserSession = imapmemserver.NewUserSession(s.user)
			return nil
		}}, nil
	}
	return nil, imapserver.ErrAuthFailed
}

// xoauth2Server reads the client's initial response `user=<u>^Aauth=Bearer <t>^A^A`.
type xoauth2Server struct {
	check func(user, token string) error
}

func (x xoauth2Server) Next(response []byte) ([]byte, bool, error) {
	var user, token string
	for _, part := range strings.Split(string(response), "\x01") {
		switch {
		case strings.HasPrefix(part, "user="):
			user = strings.TrimPrefix(part, "user=")
		case strings.HasPrefix(part, "auth=Bearer "):
			token = strings.TrimPrefix(part, "auth=Bearer ")
		}
	}
	if user == "" || token == "" {
		return nil, true, errors.New("malformed XOAUTH2 response")
	}
	return nil, true, x.check(user, token)
}
