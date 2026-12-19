// @file auth.go
// @description Sign-in for DAV: HTTP Basic with a device password, the two limiters, and the viewer behind the device.
// Used by: server.go.
//
// The account password is never accepted here (devices.Verify only knows device passwords). A failure of any kind
// answers 401 with the same text, so a caller learns nothing about which part was wrong. Only presented-and-wrong
// credentials count, towards 20 failures a minute per address and user name and 100 a minute per address
// (limits.go); the first request of a phone has none and is free. The password is never looked at while blocked.
package dav

import (
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/devices"
)

const wwwAuthenticate = `Basic realm="Harbour", charset="UTF-8"`

func (q *rq) unauthorized() {
	q.w.Header().Set("WWW-Authenticate", wwwAuthenticate)
	q.fail(http.StatusUnauthorized, "sign in with a device password")
}

func (q *rq) tooMany(wait time.Duration) {
	q.w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	q.fail(http.StatusTooManyRequests, "too many requests")
}

// authenticate signs the request in. It writes the answer itself and returns false when it does not.
func (q *rq) authenticate() bool {
	s := q.s
	ip := clientIP(q.r)
	name, pass, ok := q.r.BasicAuth()
	if blocked, wait := s.lim.blocked(ip, name, ok); blocked {
		q.tooMany(wait)
		return false
	}
	if !ok {
		q.unauthorized()
		return false
	}
	cred, err := s.dev.Verify(name, pass)
	if err != nil && !devices.IsBadCredentials(err) {
		q.fail(http.StatusInternalServerError, fmt.Sprintf("verify device: %v", err))
		return false
	}
	if err != nil || cred == nil {
		s.lim.fail(ip, name)
		q.unauthorized()
		return false
	}
	rec, err := s.app.FindRecordById("users", cred.UserID)
	if err != nil {
		// A removed person: their devices go with them, so this is a sign-in failure, not a server error.
		q.unauthorized()
		return false
	}
	if rec.GetString("role") != "adult" {
		q.unauthorized() // a kid has no device password; one that somehow exists opens nothing
		return false
	}
	if allowed, wait := s.lim.take(cred.DeviceID); !allowed {
		q.tooMany(wait)
		return false
	}
	s.dev.Touch(cred, q.r.UserAgent())
	s.ensureFor(rec)
	q.user, q.cred, q.v = rec, cred, ViewerOf(rec)
	return true
}

// ensureFor makes sure the family space and the person's own collections exist. Both are idempotent and normally
// created by hooks when the household or the person is; this is the safety net for data made before the hooks ran.
func (s *Server) ensureFor(rec *core.Record) {
	s.ensureOnce.Do(func() {
		if err := s.store.EnsureFamilySpace(s.bg()); err != nil {
			log.Printf("[dav] ensure family space: %v", err)
		}
	})
	if _, loaded := s.ensured.LoadOrStore(rec.Id+":"+rec.GetString("role"), true); loaded {
		return
	}
	if err := s.store.EnsurePersonCollections(s.bg(), rec); err != nil {
		s.ensured.Delete(rec.Id + ":" + rec.GetString("role"))
		log.Printf("[dav] ensure collections of %s: %v", rec.Id, err)
	}
}
