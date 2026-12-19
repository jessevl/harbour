// @file client_test.go
// @description Under Yard the client reaches the configured Compass host on a private address (netguard allows that
// one host) and nothing else: a redirect to another private host is refused. An address an admin typed is reached only
// on the local network: a public address is refused when the connection is made. Capabilities without tasks (Compass
// still loading its models) are read again after a minute, not ten.
package compass

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"harbour/internal/netguard"
)

func TestClientReachesOnlyTheConfiguredHost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/health" && r.URL.Query().Get("hop") == "" {
			w.Write([]byte(`{"status":"ok","version":"1"}`))
			return
		}
		http.Error(w, "no", http.StatusNotFound)
	}))
	defer srv.Close()
	port := srv.URL[strings.LastIndex(srv.URL, ":")+1:]

	c := NewClient(func() Config { return Config{URL: "http://localhost:" + port, Token: "t", Managed: true} })
	if _, err := c.Health(context.Background()); err != nil {
		t.Fatalf("the configured host on loopback must be reachable: %v", err)
	}

	// The same server under another name: its host is not the configured one, so netguard refuses the loopback dial.
	other := httptest.NewServer(http.RedirectHandler(srv.URL+"/v1/health?hop=1", http.StatusFound))
	defer other.Close()
	oport := other.URL[strings.LastIndex(other.URL, ":")+1:]
	c = NewClient(func() Config { return Config{URL: "http://localhost:" + oport, Token: "t", Managed: true} })
	_, err := c.Health(context.Background())
	if err == nil || !errors.Is(err, netguard.ErrBlocked) {
		t.Fatalf("a redirect to 127.0.0.1 must be refused, got %v", err)
	}
}

func TestAdminAddressReachesOnlyTheLocalNetwork(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":"ok","version":"1"}`))
	}))
	defer srv.Close()
	port := srv.URL[strings.LastIndex(srv.URL, ":")+1:]
	c := NewClient(func() Config { return Config{URL: "http://localhost:" + port, Token: "t"} })
	if _, err := c.Health(context.Background()); err != nil {
		t.Fatalf("a local Compass must be reachable: %v", err)
	}
	// A public address (a stored one from before the rule, or a name DNS points away) is refused at the dial.
	c = NewClient(func() Config { return Config{URL: "http://203.0.113.7:8040", Token: "t"} })
	if _, err := c.Text(context.Background(), "thread_gist", map[string]any{}, Later); !errors.Is(err, netguard.ErrBlocked) {
		t.Fatalf("a public Compass must be refused, got %v", err)
	}
}

func TestCapabilitiesWhileLoadingAreReadAgainSoon(t *testing.T) {
	var ready atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ready.Load() {
			w.Write([]byte(`{"version":"1","tasks":["thread_gist"],"loading":[]}`))
			return
		}
		w.Write([]byte(`{"version":"1","tasks":[],"loading":[{"model":"text"}]}`))
	}))
	defer srv.Close()
	port := srv.URL[strings.LastIndex(srv.URL, ":")+1:]
	now := time.Now()
	c := NewClient(func() Config { return Config{URL: "http://localhost:" + port, Token: "t", Managed: true} })
	c.nowClock = func() time.Time { return now }
	if caps, err := c.Capabilities(context.Background()); err != nil || caps.HasTask("thread_gist") {
		t.Fatalf("loading: %+v, %v", caps, err)
	}
	ready.Store(true)
	now = now.Add(30 * time.Second)
	if caps, _ := c.Capabilities(context.Background()); caps.HasTask("thread_gist") {
		t.Error("read again within the minute")
	}
	now = now.Add(31 * time.Second)
	if caps, _ := c.Capabilities(context.Background()); !caps.HasTask("thread_gist") {
		t.Error("a Compass that finished loading is not seen for ten minutes")
	}
	now = now.Add(5 * time.Minute)
	ready.Store(false)
	if caps, _ := c.Capabilities(context.Background()); !caps.HasTask("thread_gist") {
		t.Error("ready capabilities are read again before ten minutes")
	}
}
