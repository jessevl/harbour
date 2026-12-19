// @file middleware.go
// @description Global middleware: admin UI restriction, auth-endpoint rate limiting and security headers. The shared pieces (path tests, the superuser guard, the headers, the health endpoint) are Frameer's Go kit (middleware).
//
// The admin UI answers 404 (not 403) unless it is allowed, so a
// scan cannot tell it exists; setup and accepting an invitation share the sign-in limiter, because both end in a
// password and a token. The client IP comes from PocketBase's RealIP (it honours the configured trusted proxy headers).
// HSTS is left to the reverse proxy; the PocketBase admin UI is exempt from the CSP because it ships inline scripts.
// Used by: internal/server.
package server

import (
	"net/http"
	"path"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	kitmw "github.com/jessevl/frameer/go/middleware"

	"harbour/internal/config"
	"harbour/internal/suite"
)

// contentSecurityPolicy is written for a Vite build: all scripts and styles come from the same origin.
// 'unsafe-inline' for styles is required by React's style attributes. frame-src allows blob: for the sandboxed frame
// that shows mail.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; " +
	"font-src 'self' data:; " +
	"connect-src 'self'; " +
	"media-src 'self' blob:; " +
	"worker-src 'self' blob:; " +
	"frame-src 'self' blob:; " +
	"frame-ancestors 'self'; " +
	"base-uri 'self'; " +
	"form-action 'self'; " +
	"object-src 'none'"

const permissionsPolicy = "camera=(), microphone=(), geolocation=(), interest-cohort=()"

// authAttemptsPerMinute caps sensitive auth requests per client IP.
const authAttemptsPerMinute = 5

// isPasswordResetByMailPath matches the two PocketBase routes of "forgot password" on every auth collection. A Harbour
// server has no mail server to send the link, so people reset a password through Yard or HARBOUR_RESET_ADMIN_PASSWORD
// and these routes answer 404. PocketBase writes its 204 before any hook runs, so this has to be a path check here.
func isPasswordResetByMailPath(urlPath string) bool {
	if !strings.HasPrefix(urlPath, "/api/collections/") {
		return false
	}
	switch path.Base(urlPath) {
	case "request-password-reset", "confirm-password-reset":
		return strings.Count(strings.TrimPrefix(urlPath, "/api/collections/"), "/") == 1
	}
	return false
}

// isRateLimitedAuthPath matches POST /api/collections/{collection}/{action} for the actions above, for every
// auth collection (superuser logins included), and the two household endpoints that set a password:
// POST /api/setup and POST /api/invitations/{token}/accept (and /api/claim/{token}/accept), plus POST /api/account/password,
// which asks for the old password and so can be used to guess it.
func isRateLimitedAuthPath(method, urlPath string) bool {
	if method != http.MethodPost {
		return false
	}
	if urlPath == "/api/setup" || urlPath == "/api/account/password" || urlPath == "/api/suite/signin" { // signing in with Yard is limited like password sign-in
		return true
	}
	if (strings.HasPrefix(urlPath, "/api/invitations/") || strings.HasPrefix(urlPath, "/api/claim/")) && strings.HasSuffix(urlPath, "/accept") {
		return true
	}
	if strings.HasPrefix(urlPath, "/api/care/answers/") { // a helper answering from an e-mailed link: the token is the credential
		return true
	}
	return kitmw.IsAuthAction(urlPath)
}

// securityMiddleware applies the admin UI restriction, auth rate limiting, and the security headers.
func securityMiddleware(app core.App, cfg config.Config, authLimiter *RateLimiter, managed *suite.Managed) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		urlPath := e.Request.URL.Path
		adminUI := kitmw.IsAdminUIPath(urlPath)

		// On a public name (Yard's gate) the dashboard and superuser tokens do not exist, for every client address;
		// a superuser token minted at home must not work outside, and the dashboard is never shown to a public address.
		if err := kitmw.GuardSuperuser(e, adminUI, func(r *http.Request) bool { return managed.PublicHost(app, r) }); err != nil {
			return err
		}
		if adminUI && !cfg.AllowAdminUI && !app.IsDev() {
			return e.NotFoundError("", nil)
		}

		if isPasswordResetByMailPath(urlPath) {
			return e.NotFoundError("", nil)
		}

		if isRateLimitedAuthPath(e.Request.Method, urlPath) && !authLimiter.Allow(e.RealIP()) {
			return e.TooManyRequestsError("Too many authentication attempts. Please try again in a minute.", nil)
		}

		h := e.Response.Header()
		kitmw.SecurityHeaders(h, permissionsPolicy)
		if !adminUI {
			h.Set("Content-Security-Policy", contentSecurityPolicy)
		}
		kitmw.RealtimeHeaders(e)

		return e.Next()
	}
}

// newAuthLimiter returns the per-IP limiter for sensitive auth requests.
func newAuthLimiter(app core.App) (*RateLimiter, error) {
	return persistentLimiter(app, "auth", authAttemptsPerMinute, time.Minute)
}
