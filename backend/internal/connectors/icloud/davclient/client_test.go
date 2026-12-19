// @file client_test.go
// @description The client never sends a password over plain http, even to an href the server named.
package davclient

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

type noRoundTrip struct{ t *testing.T }

func (n noRoundTrip) RoundTrip(*http.Request) (*http.Response, error) {
	n.t.Error("a request was sent")
	return nil, errors.New("sent")
}

func TestDoRefusesPlainHTTP(t *testing.T) {
	c := &Client{HTTP: &http.Client{Transport: noRoundTrip{t}}, User: "u", Password: "secret"}
	_, err := c.Do(context.Background(), "PROPFIND", "http://dav.example.org/calendars/", nil, nil)
	if !errors.Is(err, ErrUnreachable) {
		t.Fatalf("err = %v", err)
	}
}
