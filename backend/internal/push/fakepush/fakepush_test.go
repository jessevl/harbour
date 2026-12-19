// @file fakepush_test.go
// @description The fake push service refuses what a real one would: a wrong audience, an expired token, a missing Content-Encoding and a body that is not for it; and it accepts and decrypts a good push.
package fakepush

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"harbour/internal/push/webpush"
)

func post(t *testing.T, f *Service, endpoint string, body []byte, header string, encoding string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	req.Header.Set("Authorization", header)
	if encoding != "" {
		req.Header.Set("Content-Encoding", encoding)
	}
	rec := httptest.NewRecorder()
	f.ServeHTTP(rec, req)
	return rec.Code
}

func TestFakeChecksWhatARealServiceChecks(t *testing.T) {
	f := New()
	sub := f.NewSubscription()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	body, err := webpush.Encrypt(webpush.Subscription{P256dh: sub.P256dh, Auth: sub.Auth}, []byte(`{"title":"t","body":"b"}`), 0)
	if err != nil {
		t.Fatal(err)
	}
	path := "/push/" + idOf(sub.Endpoint)
	hdr := func(endpoint string, exp time.Time) string {
		h, _ := webpush.VAPID(endpoint, "mailto:x@example.org", key, exp)
		return h
	}
	good := hdr(sub.Endpoint, time.Now().Add(time.Hour))
	if c := post(t, f, path, body, hdr("https://other.example/push/x", time.Now().Add(time.Hour)), "aes128gcm"); c != 401 {
		t.Errorf("wrong audience: %d", c)
	}
	if c := post(t, f, path, body, hdr(sub.Endpoint, time.Now().Add(-time.Hour)), "aes128gcm"); c != 401 {
		t.Errorf("expired: %d", c)
	}
	if c := post(t, f, path, body, good, ""); c != 400 {
		t.Errorf("no content encoding: %d", c)
	}
	other := f.NewSubscription()
	if c := post(t, f, "/push/"+idOf(other.Endpoint), body, good, "aes128gcm"); c != 400 {
		t.Errorf("a body for another subscription: %d", c)
	}
	if c := post(t, f, "/push/nope", body, good, "aes128gcm"); c != 404 {
		t.Errorf("unknown: %d", c)
	}
	if c := post(t, f, path, body, good, "aes128gcm"); c != 201 {
		t.Fatalf("good push: %d", c)
	}
	if got := f.Received(sub.Endpoint); len(got) != 1 || got[0].Title != "t" || got[0].Body != "b" {
		t.Errorf("received %+v", got)
	}
	f.Gone(sub.Endpoint)
	if c := post(t, f, path, body, good, "aes128gcm"); c != 410 {
		t.Errorf("gone: %d", c)
	}
	if f.Rejected(sub.Endpoint) != 3 {
		t.Errorf("rejected %d", f.Rejected(sub.Endpoint))
	}
}
