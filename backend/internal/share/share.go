// @file share.go
// @description The share service: calendars published as a secret read-only .ics link (docs/api/calendars.md), their tokens and the errors of their public route.
// Used by: internal/server (registerRoutes), routes.go, feed.go.
//
// A link is a token, not a user. Only the SHA-256 of the token is stored, so a database copy holds no working
// link. An unknown, revoked and ended link answer alike.
package share

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/visibility"
)

// Limiter is the small part of the server's rate limiter the public route needs.
type Limiter interface{ Allow(key string) bool }

// Options are what the server hands the service: the household's public address and the rate limiter of the public
// route (60 requests a minute per address). A nil limiter does not limit.
type Options struct {
	PublicURL  func() string
	PerAddress Limiter
}

// Service is the published-calendar API.
type Service struct {
	app   core.App
	store *calstore.Store
	vis   *visibility.Service
	cal   *calendar.Service
	opt   Options
}

// New creates the service.
func New(app core.App, store *calstore.Store, vis *visibility.Service, cal *calendar.Service, opt Options) *Service {
	return &Service{app: app, store: store, vis: vis, cal: cal, opt: opt}
}

// newToken returns a token (32 random bytes, base64url) and the hash that is stored.
func newToken() (token, hash string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate share token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	return token, HashToken(token), nil
}

// HashToken is the SHA-256 of a token in hex, the form in which a link is stored.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func tooMany() error {
	return router.NewTooManyRequestsError("Too many requests. Try again in a minute.", nil)
}

func notFound() error { return router.NewNotFoundError("This link has ended.", nil) }

func fieldsError(e *core.RequestEvent, message string, fields map[string]string) error {
	return e.JSON(http.StatusBadRequest, map[string]any{"status": http.StatusBadRequest, "message": message, "data": map[string]any{"fields": fields}})
}
