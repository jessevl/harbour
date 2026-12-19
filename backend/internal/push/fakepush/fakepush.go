// @file fakepush.go
// @description The fake push service: hands out subscriptions with real P-256 key pairs, checks the VAPID header (signature, aud, exp), decrypts each payload and records it. Controls: Gone (answers 410), Fail (any status), Slow.
// Used by: internal/push tests, internal/care tests, internal/server (HARBOUR_FAKE=1: its Transport and its control routes).
//
// The service lives in-process: Transport() routes https://push.fake.harbour.test/… to ServeHTTP the way the connectors' fakes do,
// so no socket opens and netguard's rule stays untouched; the host is allowed for subscription endpoints in fake mode only.
package fakepush

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/push/webpush"
)

// Host is the one host the fake answers for.
const Host = "push.fake.harbour.test"

// Subscription is what a browser would hand to Harbour, with the private half kept here.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
}

// Message is one delivery the service accepted.
type Message struct {
	Title, Body, URL, Tag, Kind string
	Urgency, TTL                string
	At                          time.Time
}

type sub struct {
	priv    *ecdh.PrivateKey
	auth    []byte
	status  int // forced answer, 0 for none
	slow    time.Duration
	got     []Message
	rejects int
}

// Service is the fake push service.
type Service struct {
	mu   sync.Mutex
	subs map[string]*sub // by endpoint path id
	Now  func() time.Time
}

// New returns an empty service.
func New() *Service { return &Service{subs: map[string]*sub{}, Now: time.Now} }

// NewSubscription makes a subscription the service will accept pushes for.
func (s *Service) NewSubscription() Subscription {
	priv, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	idb := make([]byte, 12)
	_, _ = rand.Read(idb)
	id := webpush.Encode(idb)
	s.mu.Lock()
	s.subs[id] = &sub{priv: priv, auth: auth}
	s.mu.Unlock()
	return Subscription{Endpoint: "https://" + Host + "/push/" + id, P256dh: webpush.Encode(priv.PublicKey().Bytes()), Auth: webpush.Encode(auth)}
}

func idOf(endpoint string) string { return endpoint[strings.LastIndex(endpoint, "/")+1:] }

func (s *Service) with(endpoint string, f func(*sub)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x := s.subs[idOf(endpoint)]; x != nil {
		f(x)
	}
}

// Received returns what the endpoint was sent, decrypted.
func (s *Service) Received(endpoint string) []Message {
	var out []Message
	s.with(endpoint, func(x *sub) { out = append(out, x.got...) })
	return out
}

// Rejected counts the requests the service refused (a bad VAPID header, an undecryptable body).
func (s *Service) Rejected(endpoint string) int {
	n := 0
	s.with(endpoint, func(x *sub) { n = x.rejects })
	return n
}

// Gone makes the endpoint answer 410, as a push service does for an unsubscribed browser.
func (s *Service) Gone(endpoint string) { s.Fail(endpoint, http.StatusGone) }

// Fail makes the endpoint answer the status (0 restores normal service).
func (s *Service) Fail(endpoint string, status int) {
	s.with(endpoint, func(x *sub) { x.status = status })
}

// Slow makes the endpoint wait before answering.
func (s *Service) Slow(endpoint string, d time.Duration) {
	s.with(endpoint, func(x *sub) { x.slow = d })
}

// ServeHTTP is the push service: POST /push/<id>.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/push/")
	s.mu.Lock()
	x := s.subs[id]
	s.mu.Unlock()
	if r.Method != http.MethodPost || x == nil {
		http.Error(w, "unknown subscription", http.StatusNotFound)
		return
	}
	s.mu.Lock()
	status, slow := x.status, x.slow
	s.mu.Unlock()
	if slow > 0 {
		select {
		case <-time.After(slow):
		case <-r.Context().Done():
			return
		}
	}
	if status != 0 {
		http.Error(w, "forced", status)
		return
	}
	reject := func(code int, why string) {
		s.mu.Lock()
		x.rejects++
		s.mu.Unlock()
		http.Error(w, why, code)
	}
	_, claims, err := webpush.VerifyVAPID(r.Header.Get("Authorization"))
	switch {
	case err != nil:
		reject(http.StatusUnauthorized, err.Error())
		return
	case claims.Aud != "https://"+Host:
		reject(http.StatusUnauthorized, "aud")
		return
	case claims.Exp <= s.Now().Unix() || claims.Exp > s.Now().Add(24*time.Hour+time.Minute).Unix():
		reject(http.StatusUnauthorized, "exp")
		return
	case r.Header.Get("Content-Encoding") != "aes128gcm":
		reject(http.StatusBadRequest, "Content-Encoding")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4097))
	if err != nil || len(body) > 4096 {
		reject(http.StatusRequestEntityTooLarge, "size")
		return
	}
	plain, err := webpush.Decrypt(body, x.priv, x.auth)
	if err != nil {
		reject(http.StatusBadRequest, err.Error())
		return
	}
	var p struct{ Title, Body, URL, Tag, Kind string }
	if err := json.Unmarshal(plain, &p); err != nil {
		reject(http.StatusBadRequest, "payload")
		return
	}
	s.mu.Lock()
	x.got = append(x.got, Message{Title: p.Title, Body: p.Body, URL: p.URL, Tag: p.Tag, Kind: p.Kind, Urgency: r.Header.Get("Urgency"), TTL: r.Header.Get("TTL"), At: s.Now()})
	s.mu.Unlock()
	w.WriteHeader(http.StatusCreated)
}

type transport struct{ s *Service }

// Transport routes requests for Host to the service in process.
func (s *Service) Transport() http.RoundTripper { return transport{s} }

func (t transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Hostname() != Host {
		return nil, fmt.Errorf("fakepush: %s is not a host the fake answers for", req.URL.Hostname())
	}
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	rec := httptest.NewRecorder()
	t.s.ServeHTTP(rec, req.Clone(req.Context()))
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

// RegisterRoutes binds the controls the e2e suite uses (HARBOUR_FAKE=1 only): a new subscription, what an endpoint
// received, and Gone. They are for people of the household, like the connectors' fakes.
func RegisterRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.POST("/api/fake/push/subscriptions", func(e *core.RequestEvent) error {
		if _, err := household.Require(e); err != nil {
			return err
		}
		return e.JSON(http.StatusCreated, s.NewSubscription())
	})
	r.GET("/api/fake/push/received", func(e *core.RequestEvent) error {
		if _, err := household.Require(e); err != nil {
			return err
		}
		type msg struct {
			Title string `json:"title"`
			Body  string `json:"body"`
			URL   string `json:"url"`
			Tag   string `json:"tag"`
			Kind  string `json:"kind"`
		}
		out := []msg{}
		for _, m := range s.Received(e.Request.URL.Query().Get("endpoint")) {
			out = append(out, msg{m.Title, m.Body, m.URL, m.Tag, m.Kind})
		}
		return e.JSON(http.StatusOK, out)
	})
	r.POST("/api/fake/push/gone", func(e *core.RequestEvent) error {
		if _, err := household.Require(e); err != nil {
			return err
		}
		s.Gone(e.Request.URL.Query().Get("endpoint"))
		return e.NoContent(http.StatusNoContent)
	})
}
