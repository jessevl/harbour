// @file saslx.go
// @description XOAUTH2 for IMAP and SMTP (go-sasl has PLAIN, LOGIN and OAUTHBEARER only). Microsoft accounts sign in with it.
// Used by: internal/mailsrc/imap, internal/mailsrc/smtp.
package saslx

import "github.com/emersion/go-sasl"

type xoauth2 struct{ user, token string }

// XOAuth2 returns the SASL client for Google's and Microsoft's XOAUTH2 mechanism.
func XOAuth2(user, token string) sasl.Client { return &xoauth2{user, token} }

func (x *xoauth2) Start() (string, []byte, error) {
	return "XOAUTH2", []byte("user=" + x.user + "\x01auth=Bearer " + x.token + "\x01\x01"), nil
}

// Next answers a server's error challenge (a refused token) with an empty response, as the mechanism says.
func (x *xoauth2) Next([]byte) ([]byte, error) { return []byte{}, nil }
