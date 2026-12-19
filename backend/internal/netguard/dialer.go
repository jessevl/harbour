// @file dialer.go
// @description Dialer: the TCP counterpart of NewClient, for the IMAP and SMTP connections of mail accounts. It refuses private addresses after DNS has answered, unless the admin allowed the host.
// Used by: internal/mailsrc/imap, internal/mailsrc/smtp, internal/discover. Nothing else opens a socket to a user-supplied host.
//
// The rule is the one the HTTP client keeps: the check runs in the dialer's Control hook, on the
// resolved address, so a name that resolves to 127.0.0.1 is refused as well as a literal 127.0.0.1. A host in
// Options.AllowHosts (an account the admin marked `lan`) skips it. With Options.LocalOnly the rule is the other way
// round: only the local network is reached.
package netguard

import (
	"context"
	"net"
	"time"
)

// Dialer opens TCP connections under netguard's address rule.
type Dialer struct {
	local   bool
	allow   *allowList
	guarded *net.Dialer
	open    *net.Dialer
}

// NewDialer builds a Dialer. opts.Timeout bounds one connect (default 10 s); AllowHosts as for NewClient.
func NewDialer(opts Options) *Dialer {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	if opts.LocalOnly {
		return &Dialer{local: true, allow: newAllowList(nil), guarded: &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second, Control: controlLocal}}
	}
	return &Dialer{
		allow:   newAllowList(opts.AllowHosts),
		guarded: &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second, Control: control},
		open:    &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second},
	}
}

// DialContext connects to addr ("host:port"). A refused address fails with an error wrapping ErrBlocked.
func (d *Dialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err == nil && !d.local && d.allow.hostAllowed(host) {
		return d.open.DialContext(ctx, network, addr)
	}
	return d.guarded.DialContext(ctx, network, addr)
}
