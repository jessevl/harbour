// @file smtpfake.go
// @description A real SMTP server for tests: go-smtp's server with a memory backend that records every MAIL FROM, RCPT TO and DATA, offers AUTH PLAIN (or LOGIN), STARTTLS and implicit TLS, and can refuse authentication, a recipient, or the data.
// Used by: internal/mailsrc/smtp tests, internal/mail send and account tests (tests only; nothing in production imports it).
package smtpfake

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"sync"
	"testing"

	"github.com/emersion/go-sasl"
	gosmtp "github.com/emersion/go-smtp"

	"harbour/internal/mailsrc/fakecert"
)

// Message is one delivered message.
type Message struct {
	From string
	Rcpt []string
	Data []byte
}

// Fake is a running server. Set the Refuse and Fail fields before the code under test connects.
type Fake struct {
	Username, Password string
	Host               string
	Port               int         // plain, and STARTTLS
	TLSPort            int         // implicit TLS
	TLSConfig          *tls.Config // trusts the fake's certificate
	// RefuseAuth makes every sign-in fail (535).
	RefuseAuth bool
	// LoginOnly offers AUTH LOGIN instead of PLAIN.
	LoginOnly bool
	// RefuseRcpt lists recipients answered with 550.
	RefuseRcpt map[string]bool
	// FailData makes DATA fail with 554.
	FailData bool
	// Tokens, when set, turns on AUTH XOAUTH2: it says whether token is valid for user (xoauth2.go).
	Tokens func(user, token string) bool

	mu       sync.Mutex
	messages []Message
	rcpts    int
	srv      *gosmtp.Server
}

// New starts a fake that stops when the test ends.
func New(t testing.TB, username, password string) *Fake {
	t.Helper()
	cert, pool := fakecert.New(t)
	f := &Fake{Username: username, Password: password, Host: "127.0.0.1", RefuseRcpt: map[string]bool{},
		TLSConfig: &tls.Config{RootCAs: pool, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12}}
	srv := gosmtp.NewServer(backend{f})
	srv.Domain = "smtpfake.test"
	srv.AllowInsecureAuth = true
	srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}}
	f.srv = srv
	plain, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	secure, err := tls.Listen("tcp", "127.0.0.1:0", srv.TLSConfig)
	if err != nil {
		t.Fatal(err)
	}
	f.Port, f.TLSPort = plain.Addr().(*net.TCPAddr).Port, secure.Addr().(*net.TCPAddr).Port
	go func() { _ = srv.Serve(plain) }()
	go func() { _ = srv.Serve(secure) }()
	t.Cleanup(func() { _ = srv.Close() })
	return f
}

// Messages returns what was delivered so far.
func (f *Fake) Messages() []Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Message(nil), f.messages...)
}

// RcptAttempts is how many RCPT TO commands were accepted or refused so far.
func (f *Fake) RcptAttempts() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.rcpts
}

type backend struct{ f *Fake }

func (b backend) NewSession(*gosmtp.Conn) (gosmtp.Session, error) { return &session{f: b.f}, nil }

type session struct {
	f    *Fake
	from string
	to   []string
}

func (s *session) Reset()        { s.from, s.to = "", nil }
func (s *session) Logout() error { return nil }

func (s *session) AuthMechanisms() []string {
	mechs := []string{"PLAIN"}
	if s.f.LoginOnly {
		mechs = []string{"LOGIN"}
	}
	if s.f.Tokens != nil {
		mechs = append(mechs, "XOAUTH2")
	}
	return mechs
}

func (s *session) Auth(mech string) (sasl.Server, error) {
	check := func(user, pass string) error {
		if s.f.RefuseAuth || user != s.f.Username || pass != s.f.Password {
			return gosmtp.ErrAuthFailed
		}
		return nil
	}
	if mech == "XOAUTH2" {
		return xoauth2Server{func(user, token string) error {
			if s.f.RefuseAuth || s.f.Tokens == nil || !s.f.Tokens(user, token) {
				return gosmtp.ErrAuthFailed
			}
			return nil
		}}, nil
	}
	if mech == "LOGIN" {
		return &loginServer{check: check}, nil
	}
	return sasl.NewPlainServer(func(_, user, pass string) error { return check(user, pass) }), nil
}

func (s *session) Mail(from string, _ *gosmtp.MailOptions) error { s.from = from; return nil }

func (s *session) Rcpt(to string, _ *gosmtp.RcptOptions) error {
	s.f.mu.Lock()
	s.f.rcpts++
	refused := s.f.RefuseRcpt[to]
	s.f.mu.Unlock()
	if refused {
		return &gosmtp.SMTPError{Code: 550, EnhancedCode: gosmtp.EnhancedCode{5, 1, 1}, Message: "No such user"}
	}
	s.to = append(s.to, to)
	return nil
}

func (s *session) Data(r io.Reader) error {
	body, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if s.f.FailData {
		return &gosmtp.SMTPError{Code: 554, EnhancedCode: gosmtp.EnhancedCode{5, 6, 0}, Message: "Message refused"}
	}
	s.f.mu.Lock()
	s.f.messages = append(s.f.messages, Message{From: s.from, Rcpt: s.to, Data: body})
	s.f.mu.Unlock()
	return nil
}

// loginServer is AUTH LOGIN as go-sasl's client speaks it: the username comes as the initial response, the password after a "Password:" challenge.
type loginServer struct {
	check func(user, pass string) error
	user  string
	state int
}

func (l *loginServer) Next(response []byte) ([]byte, bool, error) {
	switch l.state {
	case 0:
		l.user, l.state = string(response), 1
		return []byte("Password:"), false, nil
	case 1:
		l.state = 2
		return nil, true, l.check(l.user, string(response))
	}
	return nil, true, errors.New("unexpected response")
}
