// @file address.go
// @description Where an admin may point Compass: mail text goes to it, so it must be on the household's own
// network. Settings › Compass and Test accept only an http(s) address whose host is a private, loopback or link-local
// IP address, or a name of the local network (one label such as `compass`, or ending in .local, .lan or .home.arpa).
// The name is checked here; what it resolves to is checked again on every connection by netguard's LocalOnly dialer,
// so DNS (or a rebinding) that points the name at a public server is refused. Yard's environment is trusted as it is.
// Used by: service.go (Save), routes.go (Test), client.go (the dialer's rule).
package compass

import (
	"errors"
	"net/netip"
	"net/url"
	"strings"

	"harbour/internal/netguard"
)

// ErrNotLocal means the address is not on the household's network.
var ErrNotLocal = errors.New("compass: Compass must be on your own network: give a private address such as 192.168.1.20, or a name such as compass, compass.lan or compass.local")

// localSuffixes are the name endings of a home network.
var localSuffixes = []string{".local", ".lan", ".home.arpa"}

// CheckAddress reports whether raw is an address Compass may have: http or https, and a local host.
func CheckAddress(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("compass: the address must start with http:// or https://")
	}
	if u.User != nil {
		return errors.New("compass: the address cannot hold a name and password; give the token instead")
	}
	if !localHost(u.Hostname()) {
		return ErrNotLocal
	}
	return nil
}

// localHost reports whether a host is a local IP address or a local network name.
func localHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" {
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return netguard.Local(ip)
	}
	if !strings.Contains(host, ".") {
		return true // one label: a name only the local resolver (or Docker's) knows
	}
	for _, s := range localSuffixes {
		if strings.HasSuffix(host, s) && len(host) > len(s) {
			return true
		}
	}
	return false
}
