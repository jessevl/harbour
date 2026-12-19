// @file netguard_test.go
// @description Tests the outbound guard. httptest binds loopback, so the refusal is tested against it directly and the allow list is what lets the same server through.
package netguard

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestBlockedAddresses(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "127.8.8.8", "::1", "10.0.0.5", "172.16.0.1", "172.31.255.255", "192.168.1.1", "169.254.169.254",
		"fe80::1", "fc00::1", "fd12:3456::1", "0.0.0.0", "::", "100.64.0.1", "224.0.0.1", "::ffff:10.0.0.1", "::ffff:127.0.0.1",
		// special-purpose ranges
		"0.1.2.3", "0.255.255.255", "192.0.0.8", "192.0.2.1", "192.88.99.1", "198.18.0.1", "198.19.255.255", "198.51.100.7",
		"203.0.113.9", "240.0.0.1", "255.255.255.255",
		"::1.2.3.4", "100::1", "2001::1", "2001:db8::1", "fec0::1", "5f00::1", "3fff::1",
		// NAT64 and 6to4 carrying a blocked IPv4 address, and local-use NAT64
		"64:ff9b::a00:1", "64:ff9b::7f00:1", "64:ff9b::a9fe:a9fe", "2002:a00:1::", "2002:7f00:1::1", "2002:c0a8:101::5", "64:ff9b:1::1", "64:ff9b:1:0:0:0:808:808",
	}
	for _, s := range blocked {
		if !Blocked(netip.MustParseAddr(s)) {
			t.Errorf("%s must be blocked", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "93.184.216.34", "172.32.0.1", "2606:4700:4700::1111", "100.128.0.1", "::ffff:8.8.8.8", "198.20.0.1", "193.0.0.1", "64:ff9b::808:808", "2002:808:808::1", "2a00:1450:4001::1"} {
		if Blocked(netip.MustParseAddr(s)) {
			t.Errorf("%s must be allowed", s)
		}
	}
}

func hello() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("hi")) }))
}

func TestLoopbackIsRefused(t *testing.T) {
	srv := hello()
	defer srv.Close()

	if _, err := NewClient(Options{}).Get(srv.URL); !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v, want ErrBlocked", err)
	}
	if _, err := NewClient(Options{AllowHosts: []string{"example.org"}}).Get(srv.URL); !errors.Is(err, ErrBlocked) {
		t.Fatalf("an unrelated allowed host must not open loopback: %v", err)
	}
}

func TestAllowListLetsAHostThrough(t *testing.T) {
	srv := hello()
	defer srv.Close()
	for _, allow := range []string{"127.0.0.1", "127.0.0.0/8", " 127.0.0.1 "} { // an address, a range
		resp, err := NewClient(Options{AllowHosts: []string{allow}}).Get(srv.URL)
		if err != nil {
			t.Fatalf("allow %q: %v", allow, err)
		}
		body, err := ReadLimited(resp.Body, 10)
		resp.Body.Close()
		if err != nil || string(body) != "hi" {
			t.Fatalf("allow %q: %q %v", allow, body, err)
		}
	}
}

func TestAllowListMatchesNamesCaseInsensitively(t *testing.T) {
	a := newAllowList([]string{"Mail.Home.lan", "10.0.0.0/8", "::1"})
	for host, want := range map[string]bool{
		"mail.home.lan": true, "MAIL.HOME.LAN": true, "other.home.lan": false, "10.1.2.3": true, "11.0.0.1": false,
		"::1": true, "[::1]": true, "::ffff:10.1.2.3": true, "": false,
	} {
		if got := a.hostAllowed(host); got != want {
			t.Errorf("hostAllowed(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestRedirectToAPrivateAddressIsRefused(t *testing.T) {
	// Both servers are on loopback. The front is allowed by its literal address; the redirect goes to "localhost",
	// which is another name for the same address but is not on the list, so the dialer refuses it.
	back := hello()
	defer back.Close()
	port := back.URL[strings.LastIndex(back.URL, ":")+1:]
	front := httptest.NewServer(http.RedirectHandler("http://localhost:"+port, http.StatusFound))
	defer front.Close()

	_, err := NewClient(Options{AllowHosts: []string{"127.0.0.1"}}).Get(front.URL)
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v, want ErrBlocked", err)
	}
}

func TestRedirectLimitAndTimeout(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, srv.URL, http.StatusFound) }))
	defer srv.Close()
	if _, err := NewClient(Options{AllowHosts: []string{"127.0.0.1"}, MaxRedirects: 3}).Get(srv.URL); err == nil || !strings.Contains(err.Error(), "redirects") {
		t.Fatalf("redirect loop: %v", err)
	}

	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(300 * time.Millisecond) }))
	defer slow.Close()
	if _, err := NewClient(Options{AllowHosts: []string{"127.0.0.1"}, Timeout: 50 * time.Millisecond}).Get(slow.URL); err == nil {
		t.Fatal("a slow server must time out")
	}
}

func TestReadLimited(t *testing.T) {
	if b, err := ReadLimited(strings.NewReader("12345"), 5); err != nil || string(b) != "12345" {
		t.Fatalf("exactly at the cap: %q %v", b, err)
	}
	if _, err := ReadLimited(strings.NewReader("123456"), 5); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("over the cap: %v", err)
	}
}

func TestDialerRefusesLoopbackUnlessAllowed(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	addr := ln.Addr().String()

	if c, err := NewDialer(Options{}).DialContext(context.Background(), "tcp", addr); err == nil {
		c.Close()
		t.Fatal("loopback dialed without an allow")
	} else if !errors.Is(err, ErrBlocked) {
		t.Errorf("error = %v, want ErrBlocked", err)
	}
	for _, allow := range []string{"127.0.0.1", "127.0.0.0/8"} {
		c, err := NewDialer(Options{AllowHosts: []string{allow}}).DialContext(context.Background(), "tcp", addr)
		if err != nil {
			t.Errorf("allow %s: %v", allow, err)
			continue
		}
		c.Close()
	}
}

func TestLocalOnlyReachesTheLocalNetworkAndNothingElse(t *testing.T) {
	for addr, want := range map[string]bool{
		"10.0.0.5": true, "172.16.1.1": true, "192.168.1.40": true, "127.0.0.1": true, "::1": true, "fd00::1": true,
		"169.254.1.1": true, "fe80::1": true, "::ffff:192.168.1.2": true,
		"8.8.8.8": false, "2a00:1450::1": false, "100.64.0.1": false, "0.0.0.0": false, "224.0.0.1": false,
	} {
		if got := Local(netip.MustParseAddr(addr)); got != want {
			t.Errorf("Local(%s) = %v, want %v", addr, got, want)
		}
	}
	if err := controlLocal("tcp", "93.184.216.34:443", nil); !errors.Is(err, ErrBlocked) {
		t.Errorf("a public address at dial time: %v, want ErrBlocked", err)
	}
	if err := controlLocal("tcp", "192.168.1.5:8040", nil); err != nil {
		t.Errorf("a LAN address at dial time: %v", err)
	}

	srv := hello() // loopback is local
	defer srv.Close()
	resp, err := NewClient(Options{LocalOnly: true, AllowHosts: []string{"example.org"}}).Get(srv.URL)
	if err != nil {
		t.Fatalf("local-only to loopback: %v", err)
	}
	resp.Body.Close()
}
