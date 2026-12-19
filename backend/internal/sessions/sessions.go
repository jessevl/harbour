// @file sessions.go
// @description Signed-in browsers: a row in `sessions` per sign-in, its id carried in the token as the `sid` claim, checked on every authenticated request through a short in-memory cache, and lastSeen written at most once every five minutes. Removing a row ends that browser's session; renewing the person's token key removes all of theirs.
// Used by: internal/server (wiring: hooks, the middleware, the routes and the daily prune).
//
// PocketBase tokens are stateless JWTs signed with the person's token key, so on their own one can only be ended
// together with every other (Sign out everywhere). Every token handed to a browser is minted here instead of by PocketBase
// (OnRecordAuthRequest: sign-in, first run, invitations, the claim, a password change, a refresh), with the same claims,
// key and lifetime plus `sid`. A refresh keeps its sid; any other sign-in makes a new row. The middleware runs right
// after PocketBase's loadAuthToken, which has already verified the signature, and treats a token whose row is gone as
// no token at all (as PocketBase treats an expired one), so public routes such as the sign-in itself still answer.
// A token without a sid was issued before migration 041s, or is a superuser's impersonation token (not refreshable):
// it keeps working until it expires, and the first refresh of a refreshable one gives it a row.
package sessions

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

const (
	// Claim is the token claim that holds the session id.
	Claim = "sid"
	// touchEvery is how often lastSeen (and the address) of a session in use is written at most.
	touchEvery = 5 * time.Minute
	// trustFor is how long a session found in the database is believed without asking again. Removals in this process
	// forget the session at once; this bounds a removal the process did not see (a restore, a hand edit).
	trustFor = time.Minute
	// clientKey is where a realtime client keeps the session it subscribed with, so removing the session can sign it out.
	clientKey  = "harbour.sid"
	collection = "sessions"
)

// ErrNotFound is a session that does not exist or is not the caller's.
var ErrNotFound = errors.New("sessions: not found")

// Service owns the sessions table and the cache of sessions known to be valid.
type Service struct {
	app core.App
	now func() time.Time

	mu    sync.Mutex
	known map[string]entry // by session id
}

type entry struct {
	person  string
	checked time.Time // when the row was last read
	touched time.Time // the lastSeen the row has
}

// New returns the session service of app.
func New(app core.App) *Service {
	return &Service{app: app, now: time.Now, known: map[string]entry{}}
}

// RegisterHooks binds the hooks that mint tokens with a session, end the sessions of a renewed token key, forget a
// removed session and remember which session a realtime client subscribed with.
func (s *Service) RegisterHooks(app core.App) {
	app.OnRecordAuthRequest("users").BindFunc(s.onAuth)
	app.OnRecordAfterUpdateSuccess("users").BindFunc(func(e *core.RecordEvent) error {
		if e.Record.TokenKey() != e.Record.Original().TokenKey() {
			if err := s.RemoveAll(e.Record.Id); err != nil {
				e.App.Logger().Error("sessions: removing the sessions of a renewed token key failed", "error", err.Error())
			}
		}
		return e.Next()
	})
	app.OnRecordAfterDeleteSuccess(collection).BindFunc(func(e *core.RecordEvent) error {
		s.forget(e.Record.Id)
		return e.Next()
	})
	app.OnRealtimeSubscribeRequest().BindFunc(func(e *core.RealtimeSubscribeRequestEvent) error {
		if sid := FromRequest(e.RequestEvent); sid != "" && e.Auth != nil {
			e.Client.Set(clientKey, sid)
		}
		return e.Next()
	})
}

// Middleware drops the sign-in of a request whose session was removed. It runs right after PocketBase loads the token.
func (s *Service) Middleware() *hook.Handler[*core.RequestEvent] {
	return &hook.Handler[*core.RequestEvent]{
		Id:       "harbourSessions",
		Priority: apis.DefaultLoadAuthTokenMiddlewarePriority + 1,
		Func: func(e *core.RequestEvent) error {
			if e.Auth == nil {
				forgetDeadToken(e)
				return e.Next()
			}
			if e.Auth.Collection().Name != "users" {
				return e.Next()
			}
			sid := FromRequest(e)
			if sid == "" {
				return e.Next()
			}
			ok, err := s.valid(sid, e.Auth.Id, e.RealIP())
			if err != nil {
				// Fail closed, but not as signed out: a 401 shows the session-expired prompt, and the session is not known to be gone.
				return router.NewApiError(http.StatusServiceUnavailable, "Harbour could not check your session just now. Try again in a moment.", nil)
			}
			if !ok {
				e.Auth = nil
				forgetDeadToken(e)
			}
			return e.Next()
		},
	}
}

// publicRoutes are the routes a person reaches without a session: signing in, a first run, a claim or invitation link. A browser that still holds a token that no longer works sends it to them, and PocketBase
// (v0.42, rejectUnknownToken) would answer 401 before the route ran; the route never looks at the token, so it goes.
var publicRoutes = []string{"/api/collections/users/auth-with-password", "/api/collections/users/request-password-reset", "/api/collections/users/confirm-password-reset", "/api/config", "/api/suite/info", "/api/suite/signin", "/api/setup", "/api/claim/", "/api/invitations/"}

// forgetDeadToken drops the Authorization header of a public route's request whose token loaded no person.
func forgetDeadToken(e *core.RequestEvent) {
	if e.Request.Header.Get("Authorization") == "" {
		return
	}
	path := e.Request.URL.Path
	for _, r := range publicRoutes {
		if path == r || strings.HasSuffix(r, "/") && strings.HasPrefix(path, r) {
			e.Request.Header.Del("Authorization")
			return
		}
	}
}

// FromRequest returns the session id of the request's token, or "" for none. The signature is not checked here: call
// it only where PocketBase has verified the token (e.Auth is set from it).
func FromRequest(e *core.RequestEvent) string {
	token := e.Request.Header.Get("Authorization")
	if len(token) > 7 && strings.EqualFold(token[:7], "Bearer ") {
		token = token[7:]
	}
	if token == "" {
		return ""
	}
	claims, err := security.ParseUnverifiedJWT(token)
	if err != nil {
		return ""
	}
	sid, _ := claims[Claim].(string)
	return sid
}

// onAuth gives the token of every sign-in and refresh of a person a session.
func (s *Service) onAuth(e *core.RecordAuthRequestEvent) error {
	if e.Record.GetString("role") != "adult" {
		return e.ForbiddenError("A kid does not sign in.", nil) // a kid never has a session
	}
	claims, err := security.ParseUnverifiedJWT(e.Token)
	if refreshable, _ := claims[core.TokenClaimRefreshable].(bool); err != nil || !refreshable {
		return e.Next() // an impersonation token: short-lived and not refreshable, it has no session
	}
	sid := ""
	if e.AuthMethod == "" { // a refresh keeps the session it was made with
		sid = FromRequest(e.RequestEvent)
		if sid != "" && !s.exists(sid, e.Record.Id) {
			sid = ""
		}
	}
	if sid == "" {
		if sid, err = s.create(e.Record.Id, e.Request.UserAgent(), e.RealIP()); err != nil {
			return e.InternalServerError("", err)
		}
	} else {
		s.touch(sid, e.RealIP(), true)
	}
	token, err := Token(e.Record, sid)
	if err != nil {
		return e.InternalServerError("", err)
	}
	e.Token = token
	return e.Next()
}

// Token mints a refreshable auth token for person carrying the session id: PocketBase's own claims, key and lifetime.
func Token(person *core.Record, sid string) (string, error) {
	col := person.Collection()
	key := person.TokenKey() + col.AuthToken.Secret
	if key == "" {
		return "", core.ErrMissingSigningKey
	}
	claims := map[string]any{
		core.TokenClaimType:         core.TokenTypeAuth,
		core.TokenClaimId:           person.Id,
		core.TokenClaimCollectionId: col.Id,
		core.TokenClaimRefreshable:  true,
		Claim:                       sid,
	}
	token, err := security.NewJWT(claims, key, col.AuthToken.DurationTime())
	if err != nil {
		return "", fmt.Errorf("mint token for %s: %w", person.Id, err)
	}
	return token, nil
}

// create saves a new session of person and returns its id.
func (s *Service) create(person, userAgent, ip string) (string, error) {
	col, err := s.app.FindCachedCollectionByNameOrId(collection)
	if err != nil {
		return "", fmt.Errorf("find sessions: %w", err)
	}
	now := s.now()
	rec := core.NewRecord(col)
	rec.Set("person", person)
	rec.Set("userAgent", clip(userAgent, 500))
	rec.Set("ip", clip(ip, 100))
	rec.Set("lastSeen", dateTime(now))
	if err := s.app.Save(rec); err != nil {
		return "", fmt.Errorf("save session of %s: %w", person, err)
	}
	s.mu.Lock()
	s.known[rec.Id] = entry{person: person, checked: now, touched: now}
	s.mu.Unlock()
	return rec.Id, nil
}

// exists reports whether the session is in the database and belongs to person.
func (s *Service) exists(sid, person string) bool {
	var owner string
	err := s.app.DB().NewQuery("SELECT person FROM sessions WHERE id = {:id}").Bind(dbx.Params{"id": sid}).Row(&owner)
	return err == nil && owner == person
}

// valid reports whether the session exists and is person's, from the cache when it was read less than trustFor ago,
// and writes lastSeen when it is touchEvery old. The read happens under the lock so a removal cannot be undone by a
// read that started before it. A database error other than a missing row is returned: the caller must not take the
// session for gone.
func (s *Service) valid(sid, person, ip string) (bool, error) {
	now := s.now()
	s.mu.Lock()
	en, hit := s.known[sid]
	if !hit || now.Sub(en.checked) >= trustFor {
		var row struct {
			Person   string `db:"person"`
			LastSeen string `db:"lastSeen"`
		}
		err := s.app.DB().NewQuery("SELECT person, lastSeen FROM sessions WHERE id = {:id}").Bind(dbx.Params{"id": sid}).One(&row)
		if err != nil {
			delete(s.known, sid)
			s.mu.Unlock()
			if !errors.Is(err, sql.ErrNoRows) {
				s.app.Logger().Warn("sessions: read session", "error", err.Error())
				return false, fmt.Errorf("read session: %w", err)
			}
			return false, nil
		}
		seen, _ := types.ParseDateTime(row.LastSeen)
		en = entry{person: row.Person, checked: now, touched: seen.Time()}
		s.known[sid] = en
	}
	s.mu.Unlock()
	if en.person != person {
		return false, nil
	}
	if now.Sub(en.touched) >= touchEvery {
		s.touch(sid, ip, false)
	}
	return true, nil
}

// touch writes lastSeen and the address of a session in use; without force at most once every touchEvery.
func (s *Service) touch(sid, ip string, force bool) {
	now := s.now()
	s.mu.Lock()
	en, hit := s.known[sid]
	if hit && !force && now.Sub(en.touched) < touchEvery {
		s.mu.Unlock()
		return
	}
	if hit {
		en.touched = now
		s.known[sid] = en
	}
	s.mu.Unlock()
	_, err := s.app.DB().NewQuery("UPDATE sessions SET lastSeen = {:t}, ip = {:ip} WHERE id = {:id}").
		Bind(dbx.Params{"t": dateTime(now), "ip": clip(ip, 100), "id": sid}).Execute()
	if err != nil {
		s.app.Logger().Warn("sessions: update lastSeen", "error", err.Error())
	}
}

// Remove ends one session of person: its row goes, its token stops working and its realtime clients are signed out.
func (s *Service) Remove(person, sid string) error {
	res, err := s.app.DB().NewQuery("DELETE FROM sessions WHERE id = {:id} AND person = {:p}").Bind(dbx.Params{"id": sid, "p": person}).Execute()
	if err != nil {
		return fmt.Errorf("delete session %s: %w", sid, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	s.forget(sid)
	return nil
}

// RemoveAll ends every session of person (their token key was renewed, so none of their tokens works any more).
func (s *Service) RemoveAll(person string) error {
	var ids []string
	if err := s.app.DB().NewQuery("SELECT id FROM sessions WHERE person = {:p}").Bind(dbx.Params{"p": person}).Column(&ids); err != nil {
		return fmt.Errorf("list sessions of %s: %w", person, err)
	}
	if _, err := s.app.DB().NewQuery("DELETE FROM sessions WHERE person = {:p}").Bind(dbx.Params{"p": person}).Execute(); err != nil {
		return fmt.Errorf("delete sessions of %s: %w", person, err)
	}
	for _, id := range ids {
		s.forget(id)
	}
	return nil
}

// forget drops a session from the cache and signs out the realtime clients that subscribed with it (they stay
// connected as guests, as PocketBase does for a renewed token key, and get nothing more of the person's).
func (s *Service) forget(sid string) {
	s.mu.Lock()
	delete(s.known, sid)
	s.mu.Unlock()
	for _, c := range s.app.SubscriptionsBroker().Clients() {
		if v, _ := c.Get(clientKey).(string); v == sid {
			c.Unset(apis.RealtimeClientAuthKey)
			c.Unset(clientKey)
		}
	}
}

// Prune deletes the sessions not seen for longer than a token lives (with a day to spare): no token of theirs can
// still be valid. For the daily job.
func (s *Service) Prune() error {
	users, err := s.app.FindCachedCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users: %w", err)
	}
	cutoff := s.now().Add(-users.AuthToken.DurationTime() - 24*time.Hour)
	var ids []string
	if err := s.app.DB().NewQuery("SELECT id FROM sessions WHERE lastSeen < {:t}").Bind(dbx.Params{"t": dateTime(cutoff)}).Column(&ids); err != nil {
		return fmt.Errorf("list old sessions: %w", err)
	}
	for _, id := range ids {
		if _, err := s.app.DB().NewQuery("DELETE FROM sessions WHERE id = {:id}").Bind(dbx.Params{"id": id}).Execute(); err != nil {
			return fmt.Errorf("delete old session %s: %w", id, err)
		}
		s.forget(id)
	}
	return nil
}

func dateTime(t time.Time) string {
	d, _ := types.ParseDateTime(t.UTC())
	return d.String()
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}
