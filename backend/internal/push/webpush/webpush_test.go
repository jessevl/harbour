// @file webpush_test.go
// @description RFC 8291's worked example (section 5, appendix A) byte for byte, a round trip through Decrypt, and a VAPID token verified with ecdsa.Verify.
package webpush

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"strings"
	"testing"
	"time"
)

func mustDecode(t *testing.T, s string) []byte {
	t.Helper()
	b, err := Decode(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestEncryptMatchesRFC8291Example(t *testing.T) {
	sender, err := ecdh.P256().NewPrivateKey(mustDecode(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	sub := Subscription{
		Endpoint: "https://push.example.net/push/JzLQ3raZJfFBR0aqvOMsLrt54w4rJUsV",
		P256dh:   "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4",
		Auth:     "BTBZMqHH6r4Tts7J_aSIgg",
	}
	const text = "When I grow up, I want to be a watermelon"
	got, err := encrypt(sub, []byte(text), 4096, sender, mustDecode(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A" +
		"_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if Encode(got) != want {
		t.Fatalf("body\n got %s\nwant %s", Encode(got), want)
	}
	ua, _ := ecdh.P256().NewPrivateKey(mustDecode(t, "q1dXpw3UpT5VOmu_cf_v6ih07Aems3njxI-JWgLcM94"))
	plain, err := Decrypt(got, ua, mustDecode(t, sub.Auth))
	if err != nil || string(plain) != text {
		t.Fatalf("decrypt: %q %v", plain, err)
	}
}

func TestEncryptRoundTripAndLimits(t *testing.T) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	sub := Subscription{P256dh: Encode(ua.PublicKey().Bytes()), Auth: Encode(auth)}
	body, err := Encrypt(sub, []byte(`{"title":"Jelle asks"}`), 0)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := Decrypt(body, ua, auth)
	if err != nil || string(plain) != `{"title":"Jelle asks"}` {
		t.Fatalf("round trip: %q %v", plain, err)
	}
	if _, err := Encrypt(sub, make([]byte, MaxPayload+1), 0); err == nil {
		t.Error("a payload over 3 KiB must be refused")
	}
	if _, err := Encrypt(Subscription{P256dh: "AAAA", Auth: sub.Auth}, []byte("x"), 0); err == nil {
		t.Error("a bad p256dh must be refused")
	}
	body[len(body)-1] ^= 1
	if _, err := Decrypt(body, ua, auth); err == nil {
		t.Error("a changed body must not decrypt")
	}
}

func TestVAPID(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	exp := time.Now().Add(12 * time.Hour)
	h, err := VAPID("https://push.example.net/push/abc", "mailto:home@example.org", key, exp)
	if err != nil {
		t.Fatal(err)
	}
	pub, c, err := VerifyVAPID(h)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := PublicKey(key)
	if Encode(pub) != Encode(want) || c.Aud != "https://push.example.net" || c.Exp != exp.Unix() || c.Sub != "mailto:home@example.org" {
		t.Fatalf("claims %+v", c)
	}
	if !strings.HasPrefix(h, "vapid t=") || !strings.Contains(h, ", k=") {
		t.Fatalf("header %q", h)
	}
	i := strings.Index(h, ", k=")
	bad := h[:i-3] + "AAA" + h[i:]
	if _, _, err := VerifyVAPID(bad); err == nil {
		t.Error("a changed signature must not verify")
	}
}
