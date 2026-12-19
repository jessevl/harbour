// @file xoauth2.go
// @description The SMTP fake's XOAUTH2: a server mechanism that reads `user=<u>^Aauth=Bearer <t>^A^A` and asks Fake.Tokens whether the token is valid.
// Used by: smtpfake.go (session.Auth).
package smtpfake

import (
	"errors"
	"strings"
)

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
