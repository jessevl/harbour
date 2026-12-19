// @file origin.go
// @description The address links back to Harbour start with: HARBOUR_PUBLIC_URL, else the household's own (Yard's claim sets it), else the address the browser used for this request.
// Used by: invitations.go, internal/devices (device passwords and their profiles), internal/share (sitter links and the unlock cookie), internal/server (/api/config).
//
// The request's scheme comes from TLS on the connection or from a proxy's X-Forwarded-Proto. That header is believed
// from anyone: it can only turn http into https, and a client that lies about it gets links and a Secure cookie it
// cannot use itself, while the proxy of a real install sends it on every request.
package household

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// PublicURL is the configured address (HARBOUR_PUBLIC_URL), else the household's own, without a trailing slash; ""
// when neither is set.
func PublicURL(app core.App, configured string) string {
	if configured = strings.TrimRight(strings.TrimSpace(configured), "/"); configured != "" {
		return configured
	}
	if h, err := Get(app); err == nil {
		return strings.TrimRight(strings.TrimSpace(h.GetString("publicUrl")), "/")
	}
	return ""
}

// RequestHTTPS reports whether the request reached Harbour over https: on the connection itself, or at a proxy that
// says so in X-Forwarded-Proto.
func RequestHTTPS(e *core.RequestEvent) bool {
	if e.Request.TLS != nil {
		return true
	}
	proto, _, _ := strings.Cut(e.Request.Header.Get("X-Forwarded-Proto"), ",")
	return strings.EqualFold(strings.TrimSpace(proto), "https")
}

// RequestOrigin is the scheme and host the browser used for this request, such as "http://192.168.1.20:8070".
func RequestOrigin(e *core.RequestEvent) string {
	scheme := "http"
	if RequestHTTPS(e) {
		scheme = "https"
	}
	return scheme + "://" + e.Request.Host
}

// BaseURL is where links back to Harbour point: PublicURL, else the address of the request.
func BaseURL(e *core.RequestEvent, configured string) string {
	if u := PublicURL(e.App, configured); u != "" {
		return u
	}
	return RequestOrigin(e)
}
