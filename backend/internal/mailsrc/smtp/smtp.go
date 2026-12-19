// @file smtp.go
// @description The SMTP adapter of mailsrc.Sender: connect through netguard (implicit TLS on 465, STARTTLS on 587, plain only for a LAN account), EHLO, AUTH PLAIN or LOGIN (XOAUTH2 with a token), then MAIL FROM, RCPT TO per recipient and DATA. Dial stops after AUTH, which is the account's sign-in check.
// Used by: internal/server (as mailsrc.Dialers.SMTP), internal/mail (the sign-in test of an account, the sender job).
//
// One refused recipient fails the whole send with that address and nothing is delivered (the DATA command is never
// reached), so a person can fix the address and send again without anyone getting the mail twice.
package smtp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-sasl"
	gosmtp "github.com/emersion/go-smtp"

	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/saslx"
	"harbour/internal/netguard"
)

// Options tune a connection; the zero value is what production uses.
type Options struct {
	// TLSConfig replaces the default TLS configuration (tests give the fake's certificate).
	TLSConfig *tls.Config
	// Timeout bounds the connect, the greeting and sign-in (default 15 s).
	Timeout time.Duration
}

// Dial is mailsrc.Dialers.SMTP.
func Dial(ctx context.Context, a mailsrc.Account) (mailsrc.Sender, error) {
	return Open(ctx, a, Options{})
}

// Open is Dial with options.
func Open(ctx context.Context, a mailsrc.Account, opts Options) (mailsrc.Sender, error) {
	ep := a.SMTP
	if ep.Host == "" {
		return nil, fmt.Errorf("%w: no SMTP host", mailsrc.ErrConnect)
	}
	if ep.Port == 0 {
		ep.Port = 587
		if ep.Security == mailsrc.SecurityTLS {
			ep.Port = 465
		}
	}
	if ep.Security == mailsrc.SecurityNone && !a.LAN {
		return nil, fmt.Errorf("%w: a connection without encryption is only allowed for a server on the local network", mailsrc.ErrTLS)
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	dctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var allow []string
	if a.LAN {
		allow = a.Hosts()
	}
	conn, err := netguard.NewDialer(netguard.Options{AllowHosts: allow, Timeout: timeout}).
		DialContext(dctx, "tcp", net.JoinHostPort(ep.Host, strconv.Itoa(ep.Port)))
	if err != nil {
		return nil, mailsrc.DialError(err)
	}
	cfg := opts.TLSConfig.Clone() // nil stays nil
	if cfg == nil {
		cfg = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	if cfg.ServerName == "" {
		cfg.ServerName = ep.Host
	}
	stop := context.AfterFunc(dctx, func() { conn.Close() })
	defer stop()

	var c *gosmtp.Client
	switch ep.Security {
	case mailsrc.SecurityTLS:
		tc := tls.Client(conn, cfg)
		if err := tc.HandshakeContext(dctx); err != nil {
			conn.Close()
			return nil, fmt.Errorf("%w: %v", mailsrc.ErrTLS, err)
		}
		c = gosmtp.NewClient(tc)
	case mailsrc.SecuritySTARTTLS:
		// NewClientStartTLS sends EHLO "localhost" first; the server's answer decides whether STARTTLS is offered.
		if c, err = gosmtp.NewClientStartTLS(conn, cfg); err != nil {
			return nil, tlsOrTimeout(dctx, err)
		}
	default:
		c = gosmtp.NewClient(conn)
	}
	c.CommandTimeout = timeout
	s := &Sender{c: c}
	if err := s.hello(a); err != nil {
		c.Close()
		return nil, smtpError(dctx, err)
	}
	if err := s.auth(a); err != nil {
		c.Close()
		return nil, smtpError(dctx, err)
	}
	c.CommandTimeout = 5 * time.Minute
	return s, nil
}

func tlsOrTimeout(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("%w: %v", mailsrc.ErrTimeout, err)
	}
	return fmt.Errorf("%w: %v", mailsrc.ErrTLS, err)
}

// Sender is the SMTP implementation of mailsrc.Sender. Sends are one at a time.
type Sender struct {
	mu sync.Mutex
	c  *gosmtp.Client
}

var _ mailsrc.Sender = (*Sender)(nil)

// hello sends EHLO with the account's own domain, which is what the server logs as our name.
func (s *Sender) hello(a mailsrc.Account) error {
	name := "localhost"
	if _, domain, ok := strings.Cut(a.Address, "@"); ok && domain != "" {
		name = domain
	}
	return s.c.Hello(name)
}

func (s *Sender) auth(a mailsrc.Account) error {
	if a.Token != nil {
		token, err := a.Token(context.Background())
		if err != nil {
			return fmt.Errorf("%w: %v", mailsrc.ErrAuth, err)
		}
		return s.c.Auth(saslx.XOAuth2(a.Username, token))
	}
	user := a.Username
	if user == "" {
		user = a.Address
	}
	var cl sasl.Client
	switch {
	case s.c.SupportsAuth("PLAIN"):
		cl = sasl.NewPlainClient("", user, a.Password)
	case s.c.SupportsAuth("LOGIN"):
		cl = sasl.NewLoginClient(user, a.Password)
	default:
		return fmt.Errorf("%w: the server offers no password sign-in we can use", mailsrc.ErrProtocol)
	}
	return s.c.Auth(cl)
}

// smtpError maps a go-smtp error to the mailsrc errors.
func smtpError(ctx context.Context, err error) error {
	var se *gosmtp.SMTPError
	switch {
	case ctx.Err() != nil:
		return fmt.Errorf("%w: %v", mailsrc.ErrTimeout, err)
	case errors.As(err, &se) && (se.Code == 535 || se.Code == 534 || se.Code == 530 || se.Code == 454 || se.Code == 538):
		return fmt.Errorf("%w: %s", mailsrc.ErrAuth, strings.TrimSpace(se.Message))
	case errors.As(err, &se):
		return fmt.Errorf("%w: %d %s", mailsrc.ErrProtocol, se.Code, strings.TrimSpace(se.Message))
	case errors.Is(err, mailsrc.ErrAuth):
		return err
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return fmt.Errorf("%w: %v", mailsrc.ErrTimeout, err)
	}
	return fmt.Errorf("%w: %v", mailsrc.ErrProtocol, err)
}

// Send submits raw from `from` to every address in rcpt. A refused recipient or refused data returns a
// *mailsrc.RejectedError and nothing is delivered.
func (s *Sender) Send(ctx context.Context, from string, rcpt []string, raw []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stop := context.AfterFunc(ctx, func() { s.c.Close() })
	defer stop()
	if len(rcpt) == 0 {
		return fmt.Errorf("%w: no recipients", mailsrc.ErrRejected)
	}
	_ = s.c.Reset() // a previous send that failed half-way leaves the session mid-transaction
	if err := s.c.Mail(from, nil); err != nil {
		return sendError(ctx, "", err)
	}
	for _, r := range rcpt {
		if err := s.c.Rcpt(r, nil); err != nil {
			_ = s.c.Reset()
			return sendError(ctx, r, err)
		}
	}
	w, err := s.c.Data()
	if err != nil {
		return sendError(ctx, "", err)
	}
	if _, err := w.Write(raw); err != nil {
		_ = w.Close()
		return sendError(ctx, "", err)
	}
	if err := w.Close(); err != nil {
		return sendError(ctx, "", err)
	}
	return nil
}

func sendError(ctx context.Context, addr string, err error) error {
	var se *gosmtp.SMTPError
	if ctx.Err() == nil && errors.As(err, &se) {
		if se.Code == 535 || se.Code == 530 {
			return fmt.Errorf("%w: %s", mailsrc.ErrAuth, strings.TrimSpace(se.Message))
		}
		return &mailsrc.RejectedError{Address: addr, Detail: fmt.Sprintf("%d %s", se.Code, strings.TrimSpace(se.Message))}
	}
	return smtpError(ctx, err)
}

// Close ends the session.
func (s *Sender) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.c.Quit(); err != nil {
		return s.c.Close()
	}
	return nil
}
