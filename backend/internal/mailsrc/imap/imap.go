// @file imap.go
// @description The IMAP adapter of mailsrc.Source: connecting through netguard (implicit TLS, STARTTLS, or plain on a LAN account), signing in, and the shared plumbing of the other files.
// Used by: internal/server (as mailsrc.Dialers.IMAP), internal/mail (the sign-in test of an account).
//
// One Source holds one connection and runs one command at a time (mu). Watch uses a connection of its own so IDLE
// never blocks a sync. imapclient takes no context, so each call closes the connection when its context ends: the
// Source is then unusable and the worker dials again. QRESYNC is not offered by imapclient v2.0.0-beta.8 (its SELECT
// has no QRESYNC parameter), so changes are found with CONDSTORE's CHANGEDSINCE plus a UID SEARCH for expunged
// messages (sync.go); that costs one search when the message count does not add up.
package imap

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message/charset"

	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/saslx"
	"harbour/internal/netguard"
)

// Options tune a connection; the zero value is what production uses.
type Options struct {
	// TLSConfig replaces the default TLS configuration (tests give the fake's certificate).
	TLSConfig *tls.Config
	// Timeout bounds the connect and the greeting (default 15 s).
	Timeout time.Duration
}

// Dial is mailsrc.Dialers.IMAP: it connects, signs in and lists nothing yet.
func Dial(ctx context.Context, a mailsrc.Account) (mailsrc.Source, error) {
	return Open(ctx, a, Options{})
}

// Open is Dial with options.
func Open(ctx context.Context, a mailsrc.Account, opts Options) (mailsrc.Source, error) {
	c, err := connect(ctx, a, opts, nil)
	if err != nil {
		return nil, err
	}
	return &Source{acc: a, opts: opts, c: c, delim: "/"}, nil
}

// Source is the IMAP implementation of mailsrc.Source.
type Source struct {
	acc  mailsrc.Account
	opts Options

	mu    sync.Mutex
	c     *imapclient.Client
	delim string
}

var _ mailsrc.Source = (*Source)(nil)

// connect dials, secures and signs in. handler (optional) receives unilateral data, which Watch uses.
func connect(ctx context.Context, a mailsrc.Account, opts Options, handler *imapclient.UnilateralDataHandler) (*imapclient.Client, error) {
	ep := a.IMAP
	if ep.Host == "" {
		return nil, fmt.Errorf("%w: no IMAP host", mailsrc.ErrConnect)
	}
	if ep.Port == 0 {
		ep.Port = 993
		if ep.Security != mailsrc.SecurityTLS {
			ep.Port = 143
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
	d := netguard.NewDialer(netguard.Options{AllowHosts: lanHosts(a), Timeout: timeout})
	conn, err := d.DialContext(dctx, "tcp", net.JoinHostPort(ep.Host, strconv.Itoa(ep.Port)))
	if err != nil {
		return nil, mailsrc.DialError(err)
	}
	cio := &imapclient.Options{TLSConfig: tlsConfig(opts, ep.Host), UnilateralDataHandler: handler, WordDecoder: wordDecoder()}
	var c *imapclient.Client
	switch ep.Security {
	case mailsrc.SecurityTLS:
		tc := tls.Client(conn, cio.TLSConfig)
		if err := tc.HandshakeContext(dctx); err != nil {
			conn.Close()
			return nil, fmt.Errorf("%w: %v", mailsrc.ErrTLS, err)
		}
		c = imapclient.New(tc, cio)
	case mailsrc.SecuritySTARTTLS:
		c, err = imapclient.NewStartTLS(conn, cio)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", mailsrc.ErrTLS, err)
		}
	default:
		c = imapclient.New(conn, cio)
	}
	stop := context.AfterFunc(dctx, func() { c.Close() })
	defer stop()
	if err := c.WaitGreeting(); err != nil {
		c.Close()
		return nil, greetingError(dctx, err)
	}
	if err := login(c, a); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func greetingError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("%w: waiting for the server's greeting", mailsrc.ErrTimeout)
	}
	return fmt.Errorf("%w: %v", mailsrc.ErrProtocol, err)
}

func lanHosts(a mailsrc.Account) []string {
	if !a.LAN {
		return nil
	}
	return a.Hosts()
}

func tlsConfig(opts Options, host string) *tls.Config {
	var cfg *tls.Config
	if opts.TLSConfig != nil {
		cfg = opts.TLSConfig.Clone()
	} else {
		cfg = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	if cfg.ServerName == "" {
		cfg.ServerName = host
	}
	return cfg
}

func login(c *imapclient.Client, a mailsrc.Account) error {
	caps := c.Caps()
	if caps.Has(goimap.CapLoginDisabled) {
		return fmt.Errorf("%w: the server does not allow sign-in on this connection", mailsrc.ErrTLS)
	}
	if a.Token != nil {
		token, err := a.Token(context.Background())
		if err != nil {
			return fmt.Errorf("%w: %v", mailsrc.ErrAuth, err)
		}
		if err := c.Authenticate(saslx.XOAuth2(a.Username, token)); err != nil {
			return fmt.Errorf("%w: %v", mailsrc.ErrAuth, err)
		}
		return nil
	}
	user := a.Username
	if user == "" {
		user = a.Address
	}
	if err := c.Login(user, a.Password).Wait(); err != nil {
		var ie *goimap.Error
		if errors.As(err, &ie) {
			return fmt.Errorf("%w: %s", mailsrc.ErrAuth, strings.TrimSpace(ie.Text))
		}
		return fmt.Errorf("%w: %v", mailsrc.ErrProtocol, err)
	}
	return nil
}

func wordDecoder() *mime.WordDecoder { return &mime.WordDecoder{CharsetReader: charset.Reader} }

// guard closes the connection when ctx ends, so a blocked read returns; the returned func stops the guard.
func (s *Source) guard(ctx context.Context) func() {
	stop := context.AfterFunc(ctx, func() { s.c.Close() })
	return func() { stop() }
}

// wrap turns a command error into one of the mailsrc errors, preferring the context's.
func wrap(ctx context.Context, op string, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%s: %w", op, ctx.Err())
	}
	var ie *goimap.Error
	if errors.As(err, &ie) {
		return fmt.Errorf("%s: %w: %s", op, mailsrc.ErrProtocol, strings.TrimSpace(ie.Text))
	}
	return fmt.Errorf("%s: %w", op, err)
}

// Close ends the session.
func (s *Source) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.c.Logout().Wait()
	return s.c.Close()
}

// selectFolder selects f.Path (read-only unless write) and returns its state.
func (s *Source) selectFolder(f mailsrc.Folder, write bool) (*goimap.SelectData, error) {
	opts := &goimap.SelectOptions{ReadOnly: !write, CondStore: s.c.Caps().Has(goimap.CapCondStore)}
	data, err := s.c.Select(f.Path, opts).Wait()
	if err != nil {
		return nil, err
	}
	return data, nil
}
