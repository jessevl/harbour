// @file ics.go
// @description The fake ICS server: serves calendar feeds with ETag and Last-Modified, answers 304 to matching validators, can drop its validators, can answer a status of choice (a link that no longer works), and counts requests and 304s.
// Used by: transport.go (the hosts outlook.office365.com, calendar.google.com and *.fake.harbour.test), the connectors and icsfeed tests, the seed, HARBOUR_FAKE=1.
//
// Behaves like an Office 365 published calendar: a feed is found by host and path, `Set` replaces its text (new ETag and
// Last-Modified), and a request with If-None-Match or If-Modified-Since that still matches is a 304 with no body.
package fakes

import (
	"crypto/sha256"
	_ "embed" // the work feed
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

//go:embed testdata/work.ics
var workFeed string

// WorkFeedURL is Jelle's work calendar in the fake household.
const WorkFeedURL = "https://outlook.office365.com/owa/calendar/fake0000/calendar.ics"

// ICSRequest is one request the fake received.
type ICSRequest struct {
	URL, IfNoneMatch, IfModifiedSince string
	Status                            int
}

type feed struct {
	body         string
	etag         string
	modified     time.Time
	noValidators bool
	status       int // when set, every request answers this status (a bot check, a link that was replaced)
}

// ICS is the fake feed server. It is safe for concurrent use.
type ICS struct {
	mu          sync.Mutex
	feeds       map[string]*feed
	reqs        []ICSRequest
	notModified int
	down        bool
	now         func() time.Time
}

// NewICS returns a server that already serves the work feed.
func NewICS() *ICS {
	f := &ICS{feeds: map[string]*feed{}, now: time.Now}
	f.Set(WorkFeedURL, workFeed)
	return f
}

func keyOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return strings.ToLower(u.Host) + u.Path
}

// Set replaces (or adds) a feed's text; it gets a new ETag and Last-Modified.
func (f *ICS) Set(rawURL, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sum := sha256.Sum256([]byte(text))
	old := f.feeds[keyOf(rawURL)]
	nv := old != nil && old.noValidators
	f.feeds[keyOf(rawURL)] = &feed{body: text, etag: `"` + hex.EncodeToString(sum[:8]) + `"`, modified: f.now().UTC().Truncate(time.Second), noValidators: nv}
}

// NoValidators makes a feed answer without ETag and Last-Modified, and never with 304.
func (f *ICS) NoValidators(rawURL string, on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if fd := f.feeds[keyOf(rawURL)]; fd != nil {
		fd.noValidators = on
	}
}

// Status makes a feed answer every request with status (401, 403, 404, 410), or 0 to serve it again.
func (f *ICS) Status(rawURL string, status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if fd := f.feeds[keyOf(rawURL)]; fd != nil {
		fd.status = status
	}
}

// Down makes the host refuse connections.
func (f *ICS) Down(on bool) {
	f.mu.Lock()
	f.down = on
	f.mu.Unlock()
}

// Unavailable says whether connections are refused (the transport checks it).
func (f *ICS) Unavailable() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.down
}

// Requests is how many requests arrived.
func (f *ICS) Requests() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reqs)
}

// NotModified is how many of them were answered 304.
func (f *ICS) NotModified() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.notModified
}

// Log returns every request received.
func (f *ICS) Log() []ICSRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]ICSRequest(nil), f.reqs...)
}

// ServeHTTP serves a feed.
func (f *ICS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec := ICSRequest{URL: r.URL.Host + r.URL.Path, IfNoneMatch: r.Header.Get("If-None-Match"), IfModifiedSince: r.Header.Get("If-Modified-Since")}
	fd := f.feeds[strings.ToLower(r.Host)+r.URL.Path]
	if fd == nil {
		rec.Status = http.StatusNotFound
		f.reqs = append(f.reqs, rec)
		http.NotFound(w, r)
		return
	}
	if fd.status != 0 {
		rec.Status = fd.status
		f.reqs = append(f.reqs, rec)
		w.WriteHeader(fd.status)
		return
	}
	if !fd.noValidators {
		w.Header().Set("ETag", fd.etag)
		w.Header().Set("Last-Modified", fd.modified.Format(http.TimeFormat))
		if inm := rec.IfNoneMatch; inm != "" && inm == fd.etag {
			f.notModify(w, rec)
			return
		}
		if ims, err := http.ParseTime(rec.IfModifiedSince); err == nil && rec.IfNoneMatch == "" && !fd.modified.After(ims) {
			f.notModify(w, rec)
			return
		}
	}
	rec.Status = http.StatusOK
	f.reqs = append(f.reqs, rec)
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	_, _ = w.Write([]byte(fd.body))
}

func (f *ICS) notModify(w http.ResponseWriter, rec ICSRequest) {
	rec.Status = http.StatusNotModified
	f.reqs = append(f.reqs, rec)
	f.notModified++
	w.WriteHeader(http.StatusNotModified)
}
