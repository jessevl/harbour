// @file imapfake.go
// @description A real IMAP server for tests: go-imap's imapmemserver on loopback ports (plain with STARTTLS, and implicit TLS), one user, the usual folders, and helpers to change the mailbox behind the client's back (append, flags, expunge, a new UIDVALIDITY) or close every connection (a server restart, a network change).
// Used by: internal/mailsrc/imap tests, internal/mail worker and account tests (tests only; nothing in production imports it).
//
// imapmemserver speaks IMAP4rev1 with UIDPLUS, MOVE, IDLE and SEARCH but has no CONDSTORE and no SPECIAL-USE
// attributes (its mailboxes never get any), so the adapter's CONDSTORE and SPECIAL-USE paths are tested against a
// scripted server in the adapter's own tests, and roles here come from folder names.
package imapfake

import (
	"bytes"
	"crypto/tls"
	"io"
	"log"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"harbour/internal/mailsrc/fakecert"
)

// Folders every fake user starts with.
var Folders = []string{"INBOX", "Sent", "Drafts", "Archive", "Trash", "Junk"}

// Fake is a running server.
type Fake struct {
	Username, Password string
	Host               string
	Port               int         // plain, and STARTTLS
	TLSPort            int         // implicit TLS
	TLSConfig          *tls.Config // trusts the fake's certificate; give it to the adapter's Options

	t    testing.TB
	user *imapmemserver.User
	srv  *imapserver.Server

	logins  atomic.Int32
	tokenMu sync.Mutex
	tokens  func(user, token string) bool

	connMu sync.Mutex
	conns  []*imapserver.Conn
}

// New starts a fake with one user and the folders above. It stops when the test ends.
func New(t testing.TB, username, password string) *Fake {
	t.Helper()
	cert, pool := fakecert.New(t)
	mem := imapmemserver.New()
	var f *Fake
	user := imapmemserver.NewUser(username, password)
	for _, f := range Folders {
		if err := user.Create(f, nil); err != nil {
			t.Fatalf("create %s: %v", f, err)
		}
	}
	mem.AddUser(user)
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(c *imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			f.connMu.Lock()
			f.conns = append(f.conns, c)
			f.connMu.Unlock()
			return &tokenSession{f: f, user: user}, nil, nil
		},
		Caps: goimap.CapSet{
			goimap.CapIMAP4rev1: {}, goimap.CapUIDPlus: {}, goimap.CapMove: {}, goimap.CapNamespace: {},
			goimap.CapESearch: {}, goimap.CapListExtended: {}, goimap.CapSpecialUse: {}, goimap.CapChildren: {},
		},
		TLSConfig:    &tls.Config{Certificates: []tls.Certificate{cert}},
		InsecureAuth: true,
		Logger:       log.New(io.Discard, "", 0),
	})
	f = &Fake{Username: username, Password: password, Host: "127.0.0.1", t: t, user: user, srv: srv,
		TLSConfig: &tls.Config{RootCAs: pool, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12}}
	plain, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	secure, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	f.Port, f.TLSPort = plain.Addr().(*net.TCPAddr).Port, secure.Addr().(*net.TCPAddr).Port
	go func() { _ = srv.Serve(plain) }()
	go func() { _ = srv.Serve(secure) }()
	t.Cleanup(func() { _ = srv.Close() })
	return f
}

// DropConnections closes every connection made so far, without a BYE, as a network change does.
func (f *Fake) DropConnections() {
	f.connMu.Lock()
	defer f.connMu.Unlock()
	for _, c := range f.conns {
		_ = c.NetConn().Close()
	}
	f.conns = nil
}

type literal struct{ *bytes.Reader }

func (l literal) Size() int64 { return int64(l.Reader.Len()) }

// Append adds a message to a mailbox and returns its UID.
func (f *Fake) Append(mailbox string, raw []byte, flags ...goimap.Flag) goimap.UID {
	f.t.Helper()
	data, err := f.user.Append(mailbox, literal{bytes.NewReader(raw)}, &goimap.AppendOptions{Flags: flags, Time: time.Now()})
	if err != nil {
		f.t.Fatalf("append to %s: %v", mailbox, err)
	}
	return data.UID
}

// UIDValidity returns the current UIDVALIDITY of a mailbox.
func (f *Fake) UIDValidity(mailbox string) uint32 {
	f.t.Helper()
	st, err := f.user.Status(mailbox, &goimap.StatusOptions{UIDValidity: true})
	if err != nil {
		f.t.Fatalf("status %s: %v", mailbox, err)
	}
	return st.UIDValidity
}

// Count returns the number of messages in a mailbox.
func (f *Fake) Count(mailbox string) int {
	f.t.Helper()
	st, err := f.user.Status(mailbox, &goimap.StatusOptions{NumMessages: true})
	if err != nil {
		f.t.Fatalf("status %s: %v", mailbox, err)
	}
	return int(*st.NumMessages)
}

// Recreate deletes and creates a mailbox: its UIDVALIDITY changes and its messages are gone.
func (f *Fake) Recreate(mailbox string) {
	f.t.Helper()
	if err := f.user.Delete(mailbox); err != nil {
		f.t.Fatalf("delete %s: %v", mailbox, err)
	}
	if err := f.user.Create(mailbox, nil); err != nil {
		f.t.Fatalf("create %s: %v", mailbox, err)
	}
}

// admin runs fn on a signed-in client with mailbox selected for writing.
func (f *Fake) admin(mailbox string, fn func(c *imapclient.Client)) {
	f.t.Helper()
	c, err := imapclient.DialInsecure(net.JoinHostPort(f.Host, strconv.Itoa(f.Port)), nil)
	if err != nil {
		f.t.Fatal(err)
	}
	defer c.Close()
	if err := c.Login(f.Username, f.Password).Wait(); err != nil {
		f.t.Fatal(err)
	}
	if _, err := c.Select(mailbox, nil).Wait(); err != nil {
		f.t.Fatal(err)
	}
	fn(c)
}

// SetFlags adds and removes flags of one message.
func (f *Fake) SetFlags(mailbox string, uid goimap.UID, add, del []goimap.Flag) {
	f.t.Helper()
	f.admin(mailbox, func(c *imapclient.Client) {
		set := goimap.UIDSetNum(uid)
		if len(add) > 0 {
			if err := c.Store(set, &goimap.StoreFlags{Op: goimap.StoreFlagsAdd, Silent: true, Flags: add}, nil).Close(); err != nil {
				f.t.Fatal(err)
			}
		}
		if len(del) > 0 {
			if err := c.Store(set, &goimap.StoreFlags{Op: goimap.StoreFlagsDel, Silent: true, Flags: del}, nil).Close(); err != nil {
				f.t.Fatal(err)
			}
		}
	})
}

// Expunge removes one message for good.
func (f *Fake) Expunge(mailbox string, uid goimap.UID) {
	f.t.Helper()
	f.admin(mailbox, func(c *imapclient.Client) {
		set := goimap.UIDSetNum(uid)
		if err := c.Store(set, &goimap.StoreFlags{Op: goimap.StoreFlagsAdd, Silent: true, Flags: []goimap.Flag{goimap.FlagDeleted}}, nil).Close(); err != nil {
			f.t.Fatal(err)
		}
		if err := c.UIDExpunge(set).Close(); err != nil {
			f.t.Fatal(err)
		}
	})
}

// Flags returns the flags of one message.
func (f *Fake) Flags(mailbox string, uid goimap.UID) []goimap.Flag {
	f.t.Helper()
	var out []goimap.Flag
	f.admin(mailbox, func(c *imapclient.Client) {
		msgs, err := c.Fetch(goimap.UIDSetNum(uid), &goimap.FetchOptions{UID: true, Flags: true}).Collect()
		if err != nil || len(msgs) == 0 {
			f.t.Fatalf("fetch flags: %v", err)
		}
		out = msgs[0].Flags
	})
	return out
}
