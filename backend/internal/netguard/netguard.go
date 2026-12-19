// @file netguard.go
// @description The one HTTP client for outbound calls: timeouts, a redirect limit, a response size cap, and no private addresses unless the admin allows the host.
// Used by: internal/mail, internal/connectors, internal/compass (its one allowed host), feeds and the image proxy. Nothing else builds an http.Client.
//
// The check happens in the dialer's Control hook, after DNS has answered and before the socket connects, so a name
// that resolves to 127.0.0.1 or 169.254.169.254 is refused, and so is a redirect to one. A host the admin allowed by
// name (an IMAP or CalDAV server on the LAN) skips the check; everything else must be a public address.
package netguard

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"syscall"
	"time"
)

// ErrBlocked is wrapped by the error of a call that was refused because the address is private.
var ErrBlocked = errors.New("netguard: address not allowed")

// ErrTooLarge is returned by ReadLimited when the body is over the cap.
var ErrTooLarge = errors.New("netguard: response too large")

// Defaults used for zero Options.
const (
	DefaultTimeout      = 30 * time.Second
	DefaultMaxRedirects = 5
)

// Options tune a client.
type Options struct {
	// Timeout covers one whole call including reading the body (default 30 s).
	Timeout time.Duration
	// MaxRedirects is how many redirects are followed (default 5).
	MaxRedirects int
	// AllowHosts are the hosts that may resolve to private addresses: host names (case-insensitive), IP addresses or
	// CIDR ranges. The admin's own mail server on the LAN goes here.
	AllowHosts []string
	// LocalOnly turns the rule around: only Local addresses (the household's own network) are reached, whatever the
	// host, and AllowHosts is ignored. Compass, which receives mail text, is reached this way.
	LocalOnly bool
}

// NewClient returns a client that follows the rules above. It never uses proxy environment variables, which would
// move the connection (and the check) to the proxy.
func NewClient(opts Options) *http.Client {
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.MaxRedirects <= 0 {
		opts.MaxRedirects = DefaultMaxRedirects
	}

	dialer := NewDialer(Options{AllowHosts: opts.AllowHosts, LocalOnly: opts.LocalOnly}) // connect timeout stays 10 s
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: opts.Timeout,
		MaxIdleConns:          20,
		IdleConnTimeout:       60 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	return &http.Client{
		Timeout:   opts.Timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= opts.MaxRedirects {
				return fmt.Errorf("netguard: stopped after %d redirects", opts.MaxRedirects)
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("netguard: redirect to %q refused", req.URL.Scheme)
			}
			return nil
		},
	}
}

// control refuses a socket to a blocked address. address is "ip:port", already resolved.
func control(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: %q", ErrBlocked, address)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || Blocked(ip) {
		return fmt.Errorf("%w: %s", ErrBlocked, host)
	}
	return nil
}

// controlLocal refuses a socket to anything but a Local address. address is "ip:port", already resolved, so a name
// that resolves (or is rebound) to a public address is refused at the moment of connecting.
func controlLocal(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: %q", ErrBlocked, address)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !Local(ip) {
		return fmt.Errorf("%w: %s is not on the local network", ErrBlocked, host)
	}
	return nil
}

// Local reports whether ip is on the household's own network: a private (10/8, 172.16/12, 192.168/16, fc00::/7),
// loopback or link-local unicast address. An IPv4 address mapped into IPv6 is judged as the IPv4 address.
func Local(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	return ip.IsValid() && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast())
}

// specialPurpose lists the ranges that are never a public host: carrier-grade NAT, "this network", IETF protocol
// assignments, documentation and benchmarking ranges, reserved and broadcast space, and the IPv6 transition and
// discard ranges. Private, loopback, link-local and multicast addresses are tested by the netip methods.
var specialPurpose = mustPrefixes(
	"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15",
	"198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
	"::/96", "100::/64", "2001::/23", "2001:db8::/32", "3fff::/20", "5f00::/16", "fec0::/10",
	"64:ff9b:1::/48", // local-use NAT64: not globally routable, so refused whatever it embeds
)

func mustPrefixes(ss ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(ss))
	for i, s := range ss {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

var (
	nat64WellKnown = netip.MustParsePrefix("64:ff9b::/96")
	sixToFour      = netip.MustParsePrefix("2002::/16")
)

// Blocked reports whether ip is a private, loopback, link-local, unspecified, multicast, carrier-grade NAT or other
// special-purpose address (see specialPurpose). An IPv4 address inside an IPv6 one is judged as the IPv4 address:
// ::ffff:10.0.0.1 (mapped), 64:ff9b::a00:1 (NAT64) and 2002:a00:1:: (6to4) are all 10.0.0.1.
func Blocked(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	if !ip.IsValid() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	for _, p := range specialPurpose {
		if p.Contains(ip) {
			return true
		}
	}
	if ip.Is6() {
		b := ip.As16()
		switch {
		case nat64WellKnown.Contains(ip):
			return Blocked(netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}))
		case sixToFour.Contains(ip):
			return Blocked(netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]}))
		}
	}
	return false
}

// allowList holds the hosts that skip the address check.
type allowList struct {
	names    map[string]bool
	prefixes []netip.Prefix
}

func newAllowList(hosts []string) *allowList {
	a := &allowList{names: map[string]bool{}}
	for _, h := range hosts {
		h = strings.ToLower(strings.TrimSpace(h))
		if h == "" {
			continue
		}
		if p, err := netip.ParsePrefix(h); err == nil {
			a.prefixes = append(a.prefixes, p.Masked())
		} else if ip, err := netip.ParseAddr(h); err == nil {
			ip = ip.Unmap()
			a.prefixes = append(a.prefixes, netip.PrefixFrom(ip, ip.BitLen()))
		} else {
			a.names[h] = true
		}
	}
	return a
}

// hostAllowed matches the host the caller asked for (before DNS) against names, addresses and ranges.
func (a *allowList) hostAllowed(host string) bool {
	host = strings.ToLower(strings.Trim(host, "[]"))
	if a.names[host] {
		return true
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	for _, p := range a.prefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// ReadLimited reads all of r, or fails with ErrTooLarge when it holds more than max bytes. Use it on every response
// body: a feed or an image from the internet has no promise about its size.
func ReadLimited(r io.Reader, max int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("%w: more than %d bytes", ErrTooLarge, max)
	}
	return data, nil
}
