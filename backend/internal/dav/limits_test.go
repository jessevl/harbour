// @file limits_test.go
// @description Unit tests of the failed sign-in windows without a database: per address and user name, the looser cap per address, and the release after a minute. The conformance tests (davint) cover them through HTTP and across a restart.
package dav

import (
	"strings"
	"testing"
	"time"
)

func TestFailedSignInWindows(t *testing.T) {
	l, err := newLimits(nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 12, 20, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	const home = "203.0.113.7"

	for i := 0; i < failuresPerMin; i++ {
		l.fail(home, "Jelle@Example.org ")
	}
	if blocked, wait := l.blocked(home, "jelle@example.org", true); !blocked || wait != failureWindow {
		t.Errorf("the stale device's user: blocked %v, wait %s", blocked, wait)
	}
	if blocked, _ := l.blocked(home, "mila@example.org", true); blocked {
		t.Error("another user behind the same address is blocked")
	}
	if blocked, _ := l.blocked("198.51.100.1", "jelle@example.org", true); blocked {
		t.Error("the same user from another address is blocked")
	}
	if blocked, _ := l.blocked(home, "", false); blocked {
		t.Error("a request without credentials is blocked before the address cap")
	}

	// Spraying user names from one address meets the cap per address.
	for i := failuresPerMin; i < addrFailsPerMin; i++ {
		l.fail(home, "guess"+strings.Repeat("x", i))
	}
	for _, user := range []string{"mila@example.org", ""} {
		if blocked, _ := l.blocked(home, user, user != ""); !blocked {
			t.Errorf("%q after %d failures from the address: not blocked", user, addrFailsPerMin)
		}
	}

	// A minute later everything is released.
	now = now.Add(failureWindow)
	if blocked, _ := l.blocked(home, "jelle@example.org", true); blocked {
		t.Error("still blocked after the window")
	}
	if _, kept := l.userFails[userKey(home, "jelle@example.org")]; kept || len(l.fails) != 0 {
		t.Errorf("the windows read are not dropped once empty: %v %v", kept, l.fails)
	}
}

func TestUserKeyIsBounded(t *testing.T) {
	if k := userKey("192.0.2.1", strings.Repeat("a", 10_000)); len(k) != len("192.0.2.1 ")+maxUserKeyLen {
		t.Errorf("key length %d", len(k))
	}
	if userKey("192.0.2.1", " A@B.c ") != userKey("192.0.2.1", "a@b.c") {
		t.Error("the user name is not compared without case and spaces")
	}
}
