// @file fake.go
// @description A JMAP server for tests: an httptest server with a session resource, the API endpoint, blob upload and download, an EventSource stream and one account (Basic auth), holding mailboxes and emails in memory with state strings per type.
// Used by: internal/mailsrc/jmap tests, internal/mail account and worker tests (tests only; nothing in production imports it).
//
// It speaks the subset of RFC 8620 and 8621 that Harbour's client uses (methods.go, methods_set.go) and answers
// the way Stalwart and Fastmail do for it. `.well-known/jmap` redirects to the session. Tests change the account
// through the Fake's own methods (store.go) and sign in with the Account it returns.
package jmapfake

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/fakecert"
)

const accountID = "A1"

// Fake is a running server.
type Fake struct {
	Address, Password string
	// URL is the address to give an account: the .well-known path, which redirects to the session.
	URL string
	// TLSConfig trusts the server's certificate (NewTLS only); give it to the adapter's Options.
	TLSConfig *tls.Config
	// NoPush leaves the EventSource URL out of the session. Set it before the client connects.
	NoPush bool
	// RefuseRcpt lists the recipients a submission refuses (RefuseRecipient sets it safely).
	RefuseRcpt map[string]bool

	t   testing.TB
	srv *httptest.Server
	end chan struct{}

	mu         sync.Mutex
	mailboxes  []*mbox
	nextBox    int
	emails     map[string]*email
	blobs      map[string][]byte
	seq        int
	identities []string
	log        []logEntry
	estate     int
	mstate     int
	minState   int
	outgoing   []Outgoing
	calls      []string
	streams    map[chan string]struct{}
	failing    int
}

// New starts a fake over plain HTTP on a loopback port; sign in with an Account that has LAN set. It stops when the test ends.
func New(t testing.TB, address, password string) *Fake { return start(t, address, password, false) }

// NewTLS starts a fake over HTTPS with the shared test certificate.
func NewTLS(t testing.TB, address, password string) *Fake { return start(t, address, password, true) }

func start(t testing.TB, address, password string, secure bool) *Fake {
	t.Helper()
	f := &Fake{Address: address, Password: password, t: t, end: make(chan struct{}), streams: map[chan string]struct{}{}}
	f.initStore()
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/jmap", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/jmap/session", http.StatusFound)
	})
	mux.HandleFunc("/jmap/session", f.guard(f.session))
	mux.HandleFunc("/jmap/api", f.guard(f.api))
	mux.HandleFunc("/jmap/upload/{account}", f.guard(f.upload))
	mux.HandleFunc("/jmap/download/{account}/{blob}/{name}", f.guard(f.download))
	mux.HandleFunc("/jmap/events", f.guard(f.events))
	if secure {
		cert, pool := fakecert.New(t)
		f.srv = httptest.NewUnstartedServer(mux)
		f.srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
		f.srv.StartTLS()
		f.TLSConfig = &tls.Config{RootCAs: pool, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12}
	} else {
		f.srv = httptest.NewServer(mux)
	}
	f.URL = f.srv.URL + "/.well-known/jmap"
	t.Cleanup(func() { close(f.end); f.srv.Close() })
	return f
}

// Account is what the code under test signs in with.
func (f *Fake) Account() mailsrc.Account {
	return mailsrc.Account{Address: f.Address, Username: f.Address, Password: f.Password, JMAPURL: f.URL, LAN: true}
}

// Fail makes every API call answer with this HTTP status until it is called with 0 (a provider that is down).
func (f *Fake) Fail(status int) {
	f.mu.Lock()
	f.failing = status
	f.mu.Unlock()
}

// guard checks the Basic credentials.
func (f *Fake) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != f.Address || p != f.Password {
			w.Header().Set("WWW-Authenticate", `Basic realm="jmap"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		status := f.failing
		f.mu.Unlock()
		if status != 0 {
			http.Error(w, "down", status)
			return
		}
		next(w, r)
	}
}

func (f *Fake) session(w http.ResponseWriter, r *http.Request) {
	base := f.srv.URL
	s := map[string]any{
		"capabilities": map[string]any{
			"urn:ietf:params:jmap:core": map[string]any{"maxObjectsInGet": 500, "maxCallsInRequest": 16, "maxSizeUpload": 50 << 20},
			"urn:ietf:params:jmap:mail": map[string]any{}, "urn:ietf:params:jmap:submission": map[string]any{},
		},
		"accounts": map[string]any{accountID: map[string]any{
			"name": f.Address, "isPersonal": true, "isReadOnly": false,
			"accountCapabilities": map[string]any{"urn:ietf:params:jmap:mail": map[string]any{}, "urn:ietf:params:jmap:submission": map[string]any{}},
		}},
		"primaryAccounts": map[string]string{"urn:ietf:params:jmap:mail": accountID, "urn:ietf:params:jmap:submission": accountID},
		"username":        f.Address,
		"apiUrl":          base + "/jmap/api",
		"downloadUrl":     base + "/jmap/download/{accountId}/{blobId}/{name}?type={type}",
		"uploadUrl":       base + "/jmap/upload/{accountId}",
		"state":           "s1",
	}
	if !f.NoPush {
		s["eventSourceUrl"] = base + "/jmap/events?types={types}&closeafter={closeafter}&ping={ping}"
	}
	writeJSON(w, s)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (f *Fake) upload(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("account") != accountID {
		http.Error(w, "no such account", http.StatusNotFound)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 50<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	f.seq++
	id := fmt.Sprintf("U%d", f.seq)
	f.blobs[id] = raw
	f.mu.Unlock()
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, map[string]any{"accountId": accountID, "blobId": id, "type": r.Header.Get("Content-Type"), "size": len(raw)})
}

func (f *Fake) download(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	raw, ok := f.blobs[r.PathValue("blob")]
	f.mu.Unlock()
	if !ok || r.PathValue("account") != accountID {
		http.Error(w, "no such blob", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	_, _ = w.Write(raw)
}

// events is the EventSource stream: a "state" event for every change to Email or Mailbox.
func (f *Fake) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok || !strings.Contains(r.URL.Query().Get("types"), "Email") {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ch := make(chan string, 16)
	f.mu.Lock()
	f.streams[ch] = struct{}{}
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		delete(f.streams, ch)
		f.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	fl.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-f.end:
			return
		case data := <-ch:
			_, _ = fmt.Fprintf(w, "event: state\ndata: %s\n\n", data)
			fl.Flush()
		}
	}
}
