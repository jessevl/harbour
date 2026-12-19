// @file server.go
// @description The CalDAV and CardDAV server: construction, routing by method, sign-in, the per-request context and the error answers.
// Used by: internal/server (RegisterRoutes), tests.
//
// Harbour writes its own DAV layer. A request is: well-known redirect, OPTIONS, sign-in with a device
// password, the token bucket of that device, then one handler per method. Handlers read the tree through `calstore` and
// pass everything a person sees through `Visibility` (AGENTS.md: authorization and visibility); this file holds no
// calendar logic.
package dav

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/dav/davxml"
	"harbour/internal/devices"
	"harbour/internal/recur"
	"harbour/internal/visibility"
)

// MaxBody is the largest request body of PROPFIND, PROPPATCH, REPORT and MKCALENDAR, and the largest object.
const MaxBody = 1 << 20

// Config is the DAV part of the settings.
type Config struct {
	Rate    int    // requests a second per device password (HARBOUR_DAV_RATE); 0 means DefaultRate
	Log     bool   // one log line per request (HARBOUR_DAV_LOG=1)
	Capture string // dev only: a directory where PUT bodies are saved (HARBOUR_DAV_CAPTURE with HARBOUR_DEV)
}

// ConfigFromEnv reads HARBOUR_DAV_RATE, HARBOUR_DAV_LOG and, in dev mode, HARBOUR_DAV_CAPTURE.
func ConfigFromEnv(getenv func(string) string) Config {
	var c Config
	if n, err := strconv.Atoi(strings.TrimSpace(getenv("HARBOUR_DAV_RATE"))); err == nil && n > 0 {
		c.Rate = n
	}
	c.Log = strings.TrimSpace(getenv("HARBOUR_DAV_LOG")) == "1"
	if v, _ := strconv.ParseBool(strings.TrimSpace(getenv("HARBOUR_DEV"))); v {
		c.Capture = strings.TrimSpace(getenv("HARBOUR_DAV_CAPTURE"))
	}
	return c
}

// Server answers DAV requests.
type Server struct {
	app   core.App
	store *calstore.Store
	vis   Visibility
	dev   Devices
	cfg   Config
	lim   *limits

	mu        sync.RWMutex
	closedDay func(ctx context.Context) func(recur.Date) bool

	ensureOnce sync.Once
	ensured    sync.Map
}

// New returns the server. It fails only when the stored limiter windows cannot be read.
func New(app core.App, store *calstore.Store, vis *visibility.Service, dev *devices.Service, cfg Config) (*Server, error) {
	return newServer(app, store, NewVisibility(vis), dev, cfg)
}

func newServer(app core.App, store *calstore.Store, vis Visibility, dev Devices, cfg Config) (*Server, error) {
	lim, err := newLimits(app, cfg.Rate)
	if err != nil {
		return nil, err
	}
	return &Server{app: app, store: store, vis: vis, dev: dev, cfg: cfg, lim: lim}, nil
}

// SetClosedDay plugs in the term-time calendar, so recurring events are matched with their closed days left out
// (calendars.md, Term time). Without it expansion ignores term time; the EXDATE lines written into the objects still apply.
func (s *Server) SetClosedDay(f func(ctx context.Context) func(recur.Date) bool) {
	s.mu.Lock()
	s.closedDay = f
	s.mu.Unlock()
}

func (s *Server) closedDayFor(ctx context.Context) func(recur.Date) bool {
	s.mu.RLock()
	f := s.closedDay
	s.mu.RUnlock()
	if f == nil {
		return nil
	}
	return f(ctx)
}

// Flush writes the limiter windows; the terminate hook calls it.
func (s *Server) Flush() error { return s.lim.Flush() }

type ctxKey struct{}

// WithClientIP returns the request with the client address the limiter should use (PocketBase's RealIP).
func WithClientIP(r *http.Request, ip string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), ctxKey{}, ip))
}

func clientIP(r *http.Request) string {
	if ip, ok := r.Context().Value(ctxKey{}).(string); ok && ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// statusWriter remembers the status for the log line.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// rq is one authenticated request.
type rq struct {
	s         *Server
	w         http.ResponseWriter
	r         *http.Request
	ctx       context.Context
	user      *core.Record
	cred      *Credential
	v         Viewer
	t         Target
	viewCache map[string][]*collView
	names     map[string]string
	// computed holds a computed collection's objects once per request, by collection id, so a multiget of n names builds the list once.
	computed map[string]*computedSet
}

var methods = []string{
	"OPTIONS", "GET", "HEAD", "PUT", "DELETE", "PROPFIND", "PROPPATCH", "REPORT", "MKCALENDAR", "MKCOL", "MOVE", "COPY", "LOCK", "UNLOCK", "POST",
}

// ServeHTTP is the whole server: the well-known paths, PROPFIND on "/", and everything under /dav/.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	sw := &statusWriter{ResponseWriter: w}
	var device string
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[dav] panic on %s %s: %v", r.Method, r.URL.Path, rec)
			if sw.status == 0 {
				http.Error(sw, "internal error", http.StatusInternalServerError)
			}
		}
		if s.cfg.Log || sw.status >= 500 {
			log.Printf("[dav] %s %s %d %dms device=%s client=%q", r.Method, r.URL.Path, sw.status, time.Since(start).Milliseconds(), device, r.UserAgent())
		}
	}()
	device = s.serve(sw, r)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) (device string) {
	p := r.URL.Path
	switch {
	case p == "/.well-known/caldav" || p == "/.well-known/carddav":
		http.Redirect(w, r, "/dav/", http.StatusMovedPermanently)
		return ""
	case p == "/" && r.Method == "PROPFIND":
	case p == "/dav" || strings.HasPrefix(p, "/dav/"):
	default:
		http.NotFound(w, r)
		return ""
	}
	t := Target{Kind: KindRoot}
	if p != "/" {
		t = parseTarget(r.URL.EscapedPath())
	}
	if r.Method == http.MethodOptions {
		s.options(w, t)
		return ""
	}
	q := &rq{s: s, w: w, r: r, ctx: r.Context(), t: t, viewCache: map[string][]*collView{}, names: map[string]string{}}
	if !q.authenticate() {
		return ""
	}
	device = q.cred.DeviceID
	q.dispatch()
	return device
}

func (q *rq) dispatch() {
	if q.t.Kind == KindNone {
		q.fail(http.StatusNotFound, "not found")
		return
	}
	switch q.r.Method {
	case "PROPFIND":
		q.propfind()
	case "PROPPATCH":
		q.proppatch()
	case "REPORT":
		q.report()
	case http.MethodGet, http.MethodHead:
		q.get()
	case http.MethodPut:
		q.put()
	case http.MethodDelete:
		q.delete()
	case "MKCALENDAR", "MKCOL":
		q.mkcalendar()
	case "MOVE":
		q.move()
	default:
		q.notAllowed()
	}
}

// ---- answers ----

// fail writes a plain-text error.
func (q *rq) fail(code int, msg string) {
	if code >= 500 {
		log.Printf("[dav] %s %s: %s", q.r.Method, q.r.URL.Path, msg)
		msg = http.StatusText(code)
	}
	http.Error(q.w, msg, code)
}

// precondition writes a D:error document holding the precondition element.
func (q *rq) precondition(code int, pre *davxml.Elem) {
	q.writeXML(code, davxml.Error(pre))
}

func (q *rq) writeXML(code int, body []byte) {
	h := q.w.Header()
	h.Set("Content-Type", "application/xml; charset=utf-8")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	q.w.WriteHeader(code)
	if q.r.Method != http.MethodHead {
		_, _ = q.w.Write(body)
	}
}

func (q *rq) multistatus(rs []davxml.Response, token string) {
	q.writeXML(http.StatusMultiStatus, davxml.Multistatus(rs, token))
}

func (q *rq) notAllowed() {
	q.w.Header().Set("Allow", allowFor(q.t))
	q.fail(http.StatusMethodNotAllowed, "method not allowed")
}

// allowFor lists the methods a resource takes.
func allowFor(t Target) string {
	switch t.Kind {
	case KindObject:
		return "OPTIONS, GET, HEAD, PUT, DELETE, MOVE, PROPFIND"
	case KindCollection:
		return "OPTIONS, PROPFIND, PROPPATCH, REPORT, DELETE"
	case KindHome:
		if t.Home == homeCal {
			return "OPTIONS, PROPFIND, MKCALENDAR, MKCOL"
		}
		return "OPTIONS, PROPFIND"
	case KindPrincipal, KindPrincipals:
		return "OPTIONS, PROPFIND, REPORT"
	}
	return "OPTIONS, PROPFIND"
}

func (s *Server) options(w http.ResponseWriter, t Target) {
	h := w.Header()
	h.Set("DAV", "1, 3, calendar-access, addressbook, extended-mkcol")
	h.Set("Allow", allowFor(t))
	h.Set("Content-Length", "0")
	w.WriteHeader(http.StatusOK)
}

// readBody reads a request body of at most MaxBody bytes. It answers 413 itself when the body is larger.
func (q *rq) readBody() ([]byte, bool) {
	b, err := io.ReadAll(io.LimitReader(q.r.Body, MaxBody+1))
	if err != nil {
		q.fail(http.StatusBadRequest, "could not read the request body")
		return nil, false
	}
	if len(b) > MaxBody {
		q.fail(http.StatusRequestEntityTooLarge, "the request body is over 1 MiB")
		return nil, false
	}
	return b, true
}

// readXML reads and parses a body. An empty body gives (nil, true) when allowEmpty is set.
func (q *rq) readXML(allowEmpty bool) (*davxml.Elem, bool) {
	b, ok := q.readBody()
	if !ok {
		return nil, false
	}
	if len(bytes.TrimSpace(b)) == 0 {
		if allowEmpty {
			return nil, true
		}
		q.fail(http.StatusBadRequest, "the request needs an XML body")
		return nil, false
	}
	e, err := davxml.ParseBytes(b)
	if err != nil {
		q.fail(http.StatusBadRequest, "malformed XML")
		return nil, false
	}
	return e, true
}

// capture saves a PUT body in dev mode, for building golden files from real clients.
func (s *Server) capture(href string, body []byte) {
	if s.cfg.Capture == "" {
		return
	}
	name := strings.NewReplacer("/", "_", "\\", "_").Replace(strings.Trim(href, "/"))
	if err := os.MkdirAll(s.cfg.Capture, 0o755); err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(s.cfg.Capture, time.Now().UTC().Format("20060102T150405.000")+"-"+name), body, 0o600)
}

// isNotFound reports calstore.ErrNotFound.
func isNotFound(err error) bool { return errors.Is(err, calstore.ErrNotFound) }

var errTooLarge = errors.New("dav: the body is too large")

// readAtMost reads a request body of at most max bytes.
func readAtMost(r *http.Request, max int) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r.Body, int64(max)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > max {
		return nil, errTooLarge
	}
	return b, nil
}
